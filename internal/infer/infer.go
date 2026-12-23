// Package infer assigns a business meaning to each column from name
// tokens plus measured value evidence, and flags personal data. Every
// call carries its evidence so a reviewer can see why a role was picked
// and how much to trust it.
package infer

import (
	"fmt"
	"math"
	"strings"

	"github.com/mekala27-45/schemaglossary/internal/model"
	"github.com/mekala27-45/schemaglossary/internal/profile"
)

type candidate struct {
	role     string
	score    float64
	evidence []string
}

func (c *candidate) add(score float64, evidence string) {
	c.score += score
	c.evidence = append(c.evidence, evidence)
}

// Tokens splits a column name into lowercase word tokens.
func Tokens(name string) []string {
	var tokens []string
	var current strings.Builder
	runes := []rune(name)
	for i, r := range runes {
		switch {
		case r == '_' || r == '-' || r == ' ' || r == '.':
			if current.Len() > 0 {
				tokens = append(tokens, strings.ToLower(current.String()))
				current.Reset()
			}
		case r >= 'A' && r <= 'Z' && i > 0 && current.Len() > 0:
			previous := runes[i-1]
			if previous >= 'a' && previous <= 'z' {
				tokens = append(tokens, strings.ToLower(current.String()))
				current.Reset()
			}
			current.WriteRune(r)
		default:
			current.WriteRune(r)
		}
	}
	if current.Len() > 0 {
		tokens = append(tokens, strings.ToLower(current.String()))
	}
	return tokens
}

// Singular trims a simple plural ending from a table name.
func Singular(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, "ies") && len(lower) > 3:
		return lower[:len(lower)-3] + "y"
	case strings.HasSuffix(lower, "ses"), strings.HasSuffix(lower, "xes"):
		return lower[:len(lower)-2]
	case strings.HasSuffix(lower, "s") && !strings.HasSuffix(lower, "ss"):
		return lower[:len(lower)-1]
	default:
		return lower
	}
}

// Humanize turns a snake case name into spaced words.
func Humanize(name string) string {
	return strings.Join(Tokens(name), " ")
}

type context struct {
	table   model.Table
	index   int
	profile model.ColumnProfile
	tokens  map[string]bool
	joined  string
	values  []string
}

func (c *context) has(words ...string) bool {
	for _, word := range words {
		if c.tokens[word] {
			return true
		}
	}
	return false
}

func (c *context) contains(fragment string) bool {
	return strings.Contains(c.joined, fragment)
}

func (c *context) shareWhere(match func(string) bool) float64 {
	if len(c.values) == 0 {
		return 0
	}
	hits := 0
	for _, value := range c.values {
		if match(value) {
			hits++
		}
	}
	return float64(hits) / float64(len(c.values))
}

// Meaning infers the role of one column.
func Meaning(table model.Table, index int, measured model.ColumnProfile) model.Meaning {
	ctx := &context{table: table, index: index, profile: measured, tokens: map[string]bool{}}
	for _, token := range Tokens(measured.Name) {
		ctx.tokens[token] = true
	}
	ctx.joined = strings.Join(Tokens(measured.Name), "_")
	for _, row := range table.Rows {
		if row[index] != "" {
			ctx.values = append(ctx.values, row[index])
		}
	}
	candidates := map[string]*candidate{}
	get := func(role string) *candidate {
		if existing, ok := candidates[role]; ok {
			return existing
		}
		created := &candidate{role: role}
		candidates[role] = created
		return created
	}
	declared := table.Declared[measured.Name]
	singular := Singular(table.Name)
	name := strings.ToLower(measured.Name)

	// Keys.
	if declared.PrimaryKey {
		get("primary_key").add(0.95, "schema declares a primary key")
	}
	if name == "id" || name == singular+"_id" || name == singular+"id" {
		get("primary_key").add(0.5, "name matches the table key pattern")
	}
	if measured.Rows >= 3 && measured.UniqueRate == 1 && measured.Nulls == 0 {
		get("primary_key").add(0.35, "every row holds a distinct non null value")
	}
	if strings.HasSuffix(name, "_id") && name != singular+"_id" {
		get("foreign_key").add(0.55, "name ends in _id for another entity")
		if measured.UniqueRate < 1 && measured.Rows >= 3 {
			get("foreign_key").add(0.15, "values repeat across rows like a reference")
		}
	}
	if declared.References != "" {
		get("foreign_key").add(0.95, "schema references "+declared.References)
	}
	if measured.Type == "uuid" {
		get("identifier").add(0.45, "values hold uuid shape")
	}
	if ctx.has("uuid", "guid") {
		get("identifier").add(0.4, "name says uuid")
	}

	// Contact and identity.
	if ctx.has("email", "mail") {
		get("email_address").add(0.55, "name says email")
	}
	if measured.Type == "email" {
		get("email_address").add(0.45, "values hold email shape")
	}
	if ctx.has("phone", "mobile", "telephone", "cell") {
		get("phone_number").add(0.55, "name says phone")
	}
	if measured.Type == "phone" {
		get("phone_number").add(0.4, "values hold phone shape")
	}
	if ctx.has("ssn", "social") || ctx.contains("national_id") || ctx.contains("passport") {
		get("government_id").add(0.7, "name points at a government identifier")
	}
	if share := ctx.shareWhere(profile.LooksLikeSSN); share >= 0.5 {
		get("government_id").add(0.5, fmt.Sprintf("%.0f percent of values hold the dashed nine digit shape", share*100))
	}
	if ctx.has("card") && ctx.has("number", "no", "num") {
		get("payment_card").add(0.6, "name says card number")
	}
	if share := ctx.shareWhere(profile.LooksLikeCard); share >= 0.5 {
		get("payment_card").add(0.5, fmt.Sprintf("%.0f percent of values pass the card checksum", share*100))
	}
	if ctx.has("password", "passwd", "secret", "token", "apikey") || ctx.contains("api_key") {
		get("credential").add(0.7, "name points at a credential")
	}
	if share := ctx.shareWhere(profile.LooksLikeHash); share >= 0.8 && ctx.has("password", "hash", "secret") {
		get("credential").add(0.25, "values hold long hex hash shape")
	}
	if ctx.has("username", "login") {
		get("username").add(0.6, "name says username")
	}
	if ctx.has("firstname", "lastname", "fullname") || (ctx.has("name") && !ctx.has("file", "product", "company", "table", "column", "status")) {
		get("person_name").add(0.5, "name points at a person name")
	}
	if ctx.has("dob") || ctx.contains("birth") {
		get("date_of_birth").add(0.65, "name points at a birth date")
	}

	// Money, counts, measures.
	if ctx.has("amount", "price", "cost", "total", "subtotal", "revenue", "salary", "balance", "fee", "charge", "payment", "refund", "discount") {
		get("money_amount").add(0.5, "name points at a money amount")
	}
	if (measured.Type == "decimal") && ctx.has("amount", "price", "cost", "total", "revenue", "salary", "balance") {
		get("money_amount").add(0.3, "decimal values fit money")
	}
	if ctx.has("currency") {
		get("currency_code").add(0.65, "name says currency")
		if measured.MaxLength <= 3 && measured.Rows > 0 {
			get("currency_code").add(0.25, "values are three letters or fewer")
		}
	}
	if ctx.has("count", "quantity", "qty", "units", "seats", "attempts", "views", "clicks") {
		get("count").add(0.55, "name points at a count")
	}
	if measured.Type == "integer" && measured.NumericMin != nil && *measured.NumericMin >= 0 && ctx.has("count", "quantity", "qty", "units") {
		get("count").add(0.25, "non negative integer values fit a count")
	}
	if ctx.has("rate", "ratio", "percent", "percentage", "pct", "share", "probability", "score", "rating") {
		get("rate_or_score").add(0.5, "name points at a rate or score")
	}
	if measured.NumericMin != nil && measured.NumericMax != nil &&
		*measured.NumericMin >= 0 && *measured.NumericMax <= 1 && ctx.has("rate", "ratio", "share", "probability") {
		get("rate_or_score").add(0.3, "values sit between 0 and 1")
	}
	if ctx.has("age") {
		get("age").add(0.6, "name says age")
	}
	if ctx.has("latitude", "lat") {
		get("latitude").add(0.6, "name says latitude")
	}
	if ctx.has("longitude", "lng", "lon") {
		get("longitude").add(0.6, "name says longitude")
	}

	// Time.
	if ctx.has("created") {
		get("created_at").add(0.6, "name says created")
		if measured.Type == "datetime" {
			get("created_at").add(0.3, "values hold datetime shape")
		}
	}
	if ctx.has("updated", "modified") {
		get("updated_at").add(0.6, "name says updated")
		if measured.Type == "datetime" {
			get("updated_at").add(0.3, "values hold datetime shape")
		}
	}
	if ctx.has("deleted", "archived") {
		get("deleted_at").add(0.55, "name says deleted or archived")
	}
	if measured.Type == "datetime" {
		get("timestamp").add(0.45, "values hold datetime shape")
	}
	if strings.HasSuffix(name, "_at") && measured.Type == "datetime" {
		get("timestamp").add(0.3, "name ends in _at like an event time")
	}
	if measured.Type == "date" {
		get("calendar_date").add(0.45, "values hold date shape")
	}
	if ctx.has("date", "day") && measured.Type != "datetime" {
		get("calendar_date").add(0.3, "name points at a date")
	}

	// Categories and flags.
	if ctx.has("status", "state", "stage", "phase") {
		get("status").add(0.55, "name points at a status")
	}
	if ctx.has("type", "category", "kind", "segment", "channel", "source", "method", "plan", "tier", "level", "priority", "country", "city", "region") {
		get("category").add(0.45, "name points at a category")
	}
	if measured.Type == "enum" {
		get("category").add(0.3, fmt.Sprintf("only %d distinct values across %d rows", measured.Distinct, measured.Rows))
		if ctx.has("status", "state", "stage") {
			get("status").add(0.3, "small repeated value set fits a status")
		}
	}
	if measured.Type == "boolean" {
		get("boolean_flag").add(0.55, "values are boolean")
	}
	if ctx.has("is", "has", "active", "enabled", "verified", "deleted") && measured.Type == "boolean" {
		get("boolean_flag").add(0.3, "name reads as a yes or no flag")
	}
	if ctx.has("url", "link", "website", "homepage") {
		get("url").add(0.55, "name points at a link")
	}
	if measured.Type == "url" {
		get("url").add(0.4, "values hold url shape")
	}
	if measured.Type == "ip_address" || ctx.contains("ip_address") || name == "ip" {
		get("ip_address").add(0.6, "values or name point at an ip address")
	}
	if ctx.has("address", "street") {
		get("street_address").add(0.55, "name points at a street address")
	}
	if ctx.has("zip", "postal") {
		get("postal_code").add(0.6, "name points at a postal code")
	}
	if ctx.has("code", "sku", "slug") {
		get("code").add(0.45, "name points at a short code")
	}
	if ctx.has("title") || (ctx.has("name") && ctx.has("product", "company", "file", "table", "column")) {
		get("label").add(0.55, "name points at a display label")
	}
	if ctx.has("description", "notes", "note", "comment", "summary", "bio", "message", "body", "text") {
		get("free_text").add(0.5, "name points at free text")
	}
	if measured.MeanLength >= 40 {
		get("free_text").add(0.3, fmt.Sprintf("mean length %.0f characters reads as prose", measured.MeanLength))
	}
	if ctx.has("gender", "ethnicity", "religion", "marital") {
		get("demographic").add(0.6, "name points at a demographic attribute")
	}

	best := &candidate{role: "attribute", score: 0.35, evidence: []string{"no strong name or value signal"}}
	for _, entry := range candidates {
		if entry.score > best.score || (entry.score == best.score && entry.role < best.role) {
			best = entry
		}
	}
	confidence := math.Min(0.98, best.score)
	if declared.Comment != "" {
		best.evidence = append(best.evidence, "schema comment present")
		confidence = math.Min(0.98, confidence+0.05)
	}
	return model.Meaning{
		Role:        best.role,
		Description: describe(table.Name, measured, best.role, declared.Comment),
		Confidence:  math.Round(confidence*100) / 100,
		Evidence:    best.evidence,
	}
}

func describe(table string, measured model.ColumnProfile, role string, comment string) string {
	if comment != "" {
		return comment
	}
	human := Humanize(measured.Name)
	phrases := map[string]string{
		"primary_key":    "Unique identifier for each row in " + table + ".",
		"foreign_key":    "Reference from " + table + " to the related record it belongs to.",
		"identifier":     "Stable identifier value on " + table + ".",
		"email_address":  "Email address recorded on " + table + ".",
		"phone_number":   "Phone number recorded on " + table + ".",
		"government_id":  "Government issued identifier recorded on " + table + ". Treat as restricted.",
		"payment_card":   "Payment card number recorded on " + table + ". Treat as restricted.",
		"credential":     "Credential material recorded on " + table + ". Treat as restricted.",
		"username":       "Login name recorded on " + table + ".",
		"person_name":    "Person name recorded on " + table + ".",
		"date_of_birth":  "Date of birth recorded on " + table + ".",
		"money_amount":   "Money amount for " + human + " on " + table + ".",
		"currency_code":  "Currency code that the money amounts on " + table + " are denominated in.",
		"count":          "Count of " + human + " on " + table + ".",
		"rate_or_score":  "Rate or score for " + human + " on " + table + ".",
		"age":            "Age in years recorded on " + table + ".",
		"latitude":       "Latitude coordinate recorded on " + table + ".",
		"longitude":      "Longitude coordinate recorded on " + table + ".",
		"created_at":     "Time the " + Singular(table) + " record was created.",
		"updated_at":     "Time the " + Singular(table) + " record last changed.",
		"deleted_at":     "Time the " + Singular(table) + " record was removed, empty while it is live.",
		"timestamp":      "Timestamp for " + human + " on " + table + ".",
		"calendar_date":  "Calendar date for " + human + " on " + table + ".",
		"status":         "Lifecycle status of the " + Singular(table) + " record.",
		"category":       "Category value for " + human + " on " + table + ".",
		"boolean_flag":   "Yes or no flag for " + human + " on " + table + ".",
		"url":            "Link recorded on " + table + ".",
		"ip_address":     "Network address recorded on " + table + ".",
		"street_address": "Street address recorded on " + table + ".",
		"postal_code":    "Postal code recorded on " + table + ".",
		"code":           "Short code for " + human + " on " + table + ".",
		"label":          "Display label recorded on " + table + ".",
		"free_text":      "Free text notes for " + human + " on " + table + ".",
		"demographic":    "Demographic attribute recorded on " + table + ".",
	}
	if phrase, ok := phrases[role]; ok {
		return phrase
	}
	return "Value of " + human + " on " + table + ", stored as " + measured.Type + "."
}

// PersonalData flags columns that look like personal data, by role,
// name, and value shape. Flags drive masking in every export.
func PersonalData(table model.Table, index int, measured model.ColumnProfile, meaning model.Meaning) []model.PersonalData {
	var flags []model.PersonalData
	add := func(category, severity, basis, handling string) {
		for _, flag := range flags {
			if flag.Category == category {
				return
			}
		}
		flags = append(flags, model.PersonalData{Category: category, Severity: severity, Basis: basis, Handling: handling})
	}
	switch meaning.Role {
	case "government_id":
		add("government_id", "critical", "role is government_id", "restrict access, never export raw values")
	case "payment_card":
		add("financial", "critical", "role is payment_card", "restrict access, keep only last four digits")
	case "credential":
		add("credential", "critical", "role is credential", "restrict access, rotate on exposure")
	case "email_address", "phone_number":
		add("contact", "high", "role is "+meaning.Role, "mask in exports, limit to need to know")
	case "person_name", "username":
		add("direct_identifier", "high", "role is "+meaning.Role, "mask in exports unless identity is the point")
	case "date_of_birth", "age", "demographic":
		add("demographic", "medium", "role is "+meaning.Role, "aggregate before sharing")
	case "street_address", "postal_code", "latitude", "longitude", "ip_address":
		add("location", "medium", "role is "+meaning.Role, "coarsen or mask before sharing")
	}
	// Value shape can flag a column whose name hides the content.
	var values []string
	for _, row := range table.Rows {
		if row[index] != "" {
			values = append(values, row[index])
		}
	}
	share := func(match func(string) bool) float64 {
		if len(values) == 0 {
			return 0
		}
		hits := 0
		for _, value := range values {
			if match(value) {
				hits++
			}
		}
		return float64(hits) / float64(len(values))
	}
	if share(profile.LooksLikeSSN) >= 0.5 {
		add("government_id", "critical", "values hold the dashed nine digit shape", "restrict access, never export raw values")
	}
	if share(profile.LooksLikeCard) >= 0.5 {
		add("financial", "critical", "values pass the card checksum", "restrict access, keep only last four digits")
	}
	if measured.Type == "email" {
		add("contact", "high", "values hold email shape", "mask in exports, limit to need to know")
	}
	if measured.Type == "phone" {
		add("contact", "high", "values hold phone shape", "mask in exports, limit to need to know")
	}
	return flags
}

// IsPrimaryKey reports whether a column reads as the table key.
func IsPrimaryKey(table model.Table, measured model.ColumnProfile, meaning model.Meaning) bool {
	if table.Declared[measured.Name].PrimaryKey {
		return true
	}
	return meaning.Role == "primary_key" && meaning.Confidence >= 0.6
}
