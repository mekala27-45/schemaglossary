// Package eval runs labeled gates over the sample shop and planted
// edge cases. Every gate checks an exact expected value.
package eval

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mekala27-45/schemaglossary/internal/drift"
	"github.com/mekala27-45/schemaglossary/internal/glossary"
	"github.com/mekala27-45/schemaglossary/internal/ingest"
	"github.com/mekala27-45/schemaglossary/internal/model"
	"github.com/mekala27-45/schemaglossary/internal/sample"
)

// Result is one gate outcome.
type Result struct {
	Name   string
	Pass   bool
	Detail string
}

// Run executes every gate.
func Run() []Result {
	var results []Result
	add := func(name string, pass bool, detail string) {
		results = append(results, Result{Name: name, Pass: pass, Detail: detail})
	}
	built := glossary.Build(sample.Tables())
	roles := map[string]string{}
	flags := map[string][]string{}
	for _, table := range built.Tables {
		for _, column := range table.Columns {
			key := table.Name + "." + column.Profile.Name
			roles[key] = column.Meaning.Role
			for _, flag := range column.PersonalData {
				flags[key] = append(flags[key], flag.Category)
			}
		}
	}
	expectedRoles := map[string]string{
		"customers.customer_id": "primary_key",
		"customers.full_name":   "person_name",
		"customers.email":       "email_address",
		"customers.phone":       "phone_number",
		"customers.is_active":   "boolean_flag",
		"customers.created_at":  "created_at",
		"products.product_id":   "primary_key",
		"products.sku":          "code",
		"products.unit_price":   "money_amount",
		"products.stock_count":  "count",
		"orders.order_id":       "primary_key",
		"orders.customer_id":    "foreign_key",
		"orders.product_id":     "foreign_key",
		"orders.status":         "status",
		"orders.quantity":       "count",
		"orders.total_amount":   "money_amount",
		"orders.currency":       "currency_code",
	}
	roleHits := 0
	var roleMisses []string
	for key, want := range expectedRoles {
		if roles[key] == want {
			roleHits++
		} else {
			roleMisses = append(roleMisses, fmt.Sprintf("%s=%s want %s", key, roles[key], want))
		}
	}
	sort.Strings(roleMisses)
	add("labeled roles exact", roleHits == len(expectedRoles),
		fmt.Sprintf("%d of %d exact %s", roleHits, len(expectedRoles), strings.Join(roleMisses, "; ")))

	expectedFlags := map[string]string{
		"customers.full_name": "direct_identifier",
		"customers.email":     "contact",
		"customers.phone":     "contact",
	}
	flagHits := 0
	for key, want := range expectedFlags {
		for _, category := range flags[key] {
			if category == want {
				flagHits++
			}
		}
	}
	cleanColumns := []string{"orders.status", "orders.total_amount", "products.sku", "customers.customer_id"}
	cleanHits := 0
	for _, key := range cleanColumns {
		if len(flags[key]) == 0 {
			cleanHits++
		}
	}
	add("personal data flags exact", flagHits == len(expectedFlags) && cleanHits == len(cleanColumns),
		fmt.Sprintf("flagged %d of %d, clean %d of %d", flagHits, len(expectedFlags), cleanHits, len(cleanColumns)))

	// Frequent values must never carry flagged raw values.
	leaked := false
	for _, table := range built.Tables {
		for _, column := range table.Columns {
			if len(column.PersonalData) > 0 && len(column.Profile.TopValues) > 0 {
				leaked = true
			}
		}
	}
	add("flagged values withheld", !leaked, "no top values on flagged columns")

	expectedHints := map[string]bool{
		"orders.customer_id->customers.customer_id": true,
		"orders.product_id->products.product_id":    true,
	}
	hintHits := 0
	overlapOK := true
	for _, hint := range built.Lineage {
		key := hint.FromTable + "." + hint.FromColumn + "->" + hint.ToTable + "." + hint.ToColumn
		if expectedHints[key] {
			hintHits++
			if hint.Overlap == nil || *hint.Overlap != 1 {
				overlapOK = false
			}
			if hint.Cardinality != "many_to_one" {
				overlapOK = false
			}
		}
	}
	add("lineage hints exact", hintHits == len(expectedHints) && len(built.Lineage) == len(expectedHints) && overlapOK,
		fmt.Sprintf("%d hints, %d expected, full overlap many to one", len(built.Lineage), len(expectedHints)))

	report := drift.Compare(built, glossary.Build(sample.DriftedTables()))
	kinds := map[string]string{}
	for _, change := range report.Changes {
		kinds[change.Kind+":"+change.Column] = change.Severity
	}
	driftChecks := map[string]string{
		"column_removed:channel":      "breaking",
		"column_added:customer_email": "major",
		"column_added:is_gift":        "minor",
		"type_changed:quantity":       "minor",
		"null_rate_shift:shipped_at":  "major",
	}
	driftHits := 0
	var driftMisses []string
	for key, want := range driftChecks {
		if kinds[key] == want {
			driftHits++
		} else {
			driftMisses = append(driftMisses, fmt.Sprintf("%s=%s want %s", key, kinds[key], want))
		}
	}
	sort.Strings(driftMisses)
	add("drift changes exact", driftHits == len(driftChecks) && report.Verdict == "breaking",
		fmt.Sprintf("verdict %s, %d of %d changes exact %s", report.Verdict, driftHits, len(driftChecks), strings.Join(driftMisses, "; ")))

	same := drift.Compare(built, built)
	add("identical snapshots stable", same.Verdict == "stable" && len(same.Changes) == 0,
		fmt.Sprintf("verdict %s with %d changes", same.Verdict, len(same.Changes)))

	// Planted sensitive shapes under innocent names.
	planted := []model.Table{{Name: "vault", Columns: []string{"ref_a", "ref_b", "contact"}, Rows: [][]string{
		{"123-45-6789", "4242424242424242", "a@example.com"},
		{"234-56-7890", "4242424242424242", "b@example.com"},
		{"345-67-8901", "378282246310005", "c@example.com"},
		{"456-78-9012", "378282246310005", "d@example.com"},
	}}}
	plantedBuilt := glossary.Build(planted)
	plantedFlags := map[string]bool{}
	for _, column := range plantedBuilt.Tables[0].Columns {
		for _, flag := range column.PersonalData {
			plantedFlags[column.Profile.Name+":"+flag.Category] = true
		}
	}
	add("hidden sensitive shapes flagged",
		plantedFlags["ref_a:government_id"] && plantedFlags["ref_b:financial"] && plantedFlags["contact:contact"],
		fmt.Sprintf("flags %v", keysOf(plantedFlags)))

	// Schema description input with declared keys and reference.
	schemaJSON := []byte(`{"tables":[
		{"name":"authors","columns":[{"name":"author_id","type":"bigint","primary_key":true},{"name":"pen_name","type":"text"}]},
		{"name":"books","columns":[{"name":"book_id","type":"bigint","primary_key":true},{"name":"author_id","type":"bigint","references":"authors.author_id"},{"name":"price","type":"numeric"}]}
	]}`)
	schemaTables, err := ingest.Parse("schema", schemaJSON)
	schemaOK := err == nil
	schemaDetail := ""
	if schemaOK {
		schemaBuilt := glossary.Build(schemaTables)
		schemaOK = len(schemaBuilt.Lineage) == 1 &&
			schemaBuilt.Lineage[0].Confidence >= 0.98 &&
			schemaBuilt.Tables[1].Columns[1].ForeignKeyOf == "authors.author_id"
		schemaDetail = fmt.Sprintf("%d hints from declared reference", len(schemaBuilt.Lineage))
	} else {
		schemaDetail = err.Error()
	}
	add("schema input declared lineage", schemaOK, schemaDetail)

	refusals := []struct {
		name string
		data string
	}{
		{"duplicate column", "id,id\n1,2\n"},
		{"ragged row", "id,name\n1\n"},
		{"empty input", "  \n"},
		{"json object without tables or rows", `{"nope":1}`},
		{"schema unknown field", `{"tables":[{"name":"t","columns":[{"name":"id","bogus":1}]}]}`},
		{"json rows empty", `[]`},
	}
	refused := 0
	for _, refusal := range refusals {
		if _, err := ingest.Parse("bad", []byte(refusal.data)); err != nil {
			refused++
		}
	}
	add("invalid inputs refused", refused == len(refusals),
		fmt.Sprintf("%d of %d refused", refused, len(refusals)))
	return results
}

// Passed reports whether every gate passed.
func Passed(results []Result) bool {
	for _, result := range results {
		if !result.Pass {
			return false
		}
	}
	return true
}

func keysOf(values map[string]bool) []string {
	out := make([]string, 0, len(values))
	for key := range values {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}
