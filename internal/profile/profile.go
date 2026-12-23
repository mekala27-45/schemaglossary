// Package profile measures the shape of each column: inferred type,
// null rate, distinct count, length and numeric ranges, frequent
// values, and value patterns such as email or date shapes.
package profile

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mekala27-45/schemaglossary/internal/model"
)

var (
	emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	uuidPattern  = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	urlPattern   = regexp.MustCompile(`^https?://[^\s]+$`)
	ipv4Pattern  = regexp.MustCompile(`^(\d{1,3}\.){3}\d{1,3}$`)
	phonePattern = regexp.MustCompile(`^\+?[\d][\d\s().-]{6,}\d$`)
	ssnPattern   = regexp.MustCompile(`^\d{3}-\d{2}-\d{4}$`)
	cardPattern  = regexp.MustCompile(`^\d{13,19}$`)
	hexPattern   = regexp.MustCompile(`^[0-9a-fA-F]{16,}$`)
)

var dateLayouts = []string{"2006-01-02", "2006/01/02", "01/02/2006", "02 Jan 2006"}
var timeLayouts = []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"}

// Kind names one value shape.
type Kind string

const (
	KindInteger  Kind = "integer"
	KindDecimal  Kind = "decimal"
	KindBoolean  Kind = "boolean"
	KindDate     Kind = "date"
	KindDatetime Kind = "datetime"
	KindEmail    Kind = "email"
	KindUUID     Kind = "uuid"
	KindURL      Kind = "url"
	KindIP       Kind = "ip_address"
	KindPhone    Kind = "phone"
	KindText     Kind = "text"
)

// Classify returns the shape of one non empty cell.
func Classify(value string) Kind {
	lower := strings.ToLower(value)
	if lower == "true" || lower == "false" || lower == "yes" || lower == "no" {
		return KindBoolean
	}
	if _, err := strconv.ParseInt(value, 10, 64); err == nil {
		return KindInteger
	}
	if _, err := strconv.ParseFloat(value, 64); err == nil && strings.ContainsAny(value, ".eE") {
		return KindDecimal
	}
	for _, layout := range timeLayouts {
		if _, err := time.Parse(layout, value); err == nil {
			return KindDatetime
		}
	}
	for _, layout := range dateLayouts {
		if _, err := time.Parse(layout, value); err == nil {
			return KindDate
		}
	}
	switch {
	case emailPattern.MatchString(value):
		return KindEmail
	case uuidPattern.MatchString(value):
		return KindUUID
	case urlPattern.MatchString(value):
		return KindURL
	case ipv4Pattern.MatchString(value) && validIPv4(value):
		return KindIP
	case phonePattern.MatchString(value) && digitCount(value) >= 7 && !ssnPattern.MatchString(value):
		return KindPhone
	}
	return KindText
}

func validIPv4(value string) bool {
	for _, part := range strings.Split(value, ".") {
		number, err := strconv.Atoi(part)
		if err != nil || number > 255 {
			return false
		}
	}
	return true
}

func digitCount(value string) int {
	count := 0
	for _, r := range value {
		if r >= '0' && r <= '9' {
			count++
		}
	}
	return count
}

// LooksLikeSSN reports the dashed nine digit shape.
func LooksLikeSSN(value string) bool { return ssnPattern.MatchString(value) }

// LooksLikeCard reports a long digit run passing the Luhn check.
func LooksLikeCard(value string) bool {
	digits := strings.NewReplacer(" ", "", "-", "").Replace(value)
	if !cardPattern.MatchString(digits) {
		return false
	}
	sum := 0
	double := false
	for i := len(digits) - 1; i >= 0; i-- {
		digit := int(digits[i] - '0')
		if double {
			digit *= 2
			if digit > 9 {
				digit -= 9
			}
		}
		sum += digit
		double = !double
	}
	return sum%10 == 0
}

// LooksLikeHash reports a long hex string.
func LooksLikeHash(value string) bool { return hexPattern.MatchString(value) }

// Column measures one column of a table. keepValues controls whether
// frequent values are retained; callers turn it off for flagged columns
// after a first pass, and ProfileTable handles that ordering.
func Column(table model.Table, index int) model.ColumnProfile {
	name := table.Columns[index]
	profile := model.ColumnProfile{Name: name, Rows: len(table.Rows)}
	if declared, ok := table.Declared[name]; ok {
		profile.DeclaredType = declared.Type
	}
	kinds := map[Kind]int{}
	values := map[string]int{}
	nonNull := 0
	lengthSum := 0
	profile.MinLength = -1
	var numericSum float64
	numericCount := 0
	for _, row := range table.Rows {
		cell := row[index]
		if cell == "" {
			profile.Nulls++
			continue
		}
		nonNull++
		values[cell]++
		length := len([]rune(cell))
		lengthSum += length
		if profile.MinLength < 0 || length < profile.MinLength {
			profile.MinLength = length
		}
		if length > profile.MaxLength {
			profile.MaxLength = length
		}
		kind := Classify(cell)
		kinds[kind]++
		if kind == KindInteger || kind == KindDecimal {
			if number, err := strconv.ParseFloat(cell, 64); err == nil {
				numericSum += number
				numericCount++
				if profile.NumericMin == nil || number < *profile.NumericMin {
					value := number
					profile.NumericMin = &value
				}
				if profile.NumericMax == nil || number > *profile.NumericMax {
					value := number
					profile.NumericMax = &value
				}
			}
		}
	}
	if profile.MinLength < 0 {
		profile.MinLength = 0
	}
	profile.Distinct = len(values)
	if profile.Rows > 0 {
		profile.NullRate = round4(float64(profile.Nulls) / float64(profile.Rows))
	}
	if nonNull > 0 {
		profile.UniqueRate = round4(float64(profile.Distinct) / float64(nonNull))
		profile.MeanLength = round4(float64(lengthSum) / float64(nonNull))
	}
	if numericCount > 0 {
		mean := round4(numericSum / float64(numericCount))
		profile.NumericMean = &mean
		if profile.NumericMin != nil {
			rounded := round4(*profile.NumericMin)
			profile.NumericMin = &rounded
		}
		if profile.NumericMax != nil {
			rounded := round4(*profile.NumericMax)
			profile.NumericMax = &rounded
		}
	}
	profile.Type = inferType(kinds, nonNull, profile)
	profile.Patterns = patterns(kinds, nonNull)
	profile.TopValues = topValues(values, profile)
	return profile
}

func inferType(kinds map[Kind]int, nonNull int, profile model.ColumnProfile) string {
	if nonNull == 0 {
		if profile.DeclaredType != "" {
			return normalizeDeclared(profile.DeclaredType)
		}
		return "unknown"
	}
	share := func(kind Kind) float64 { return float64(kinds[kind]) / float64(nonNull) }
	switch {
	case share(KindBoolean) >= 0.95:
		return "boolean"
	case share(KindInteger) >= 0.98:
		return "integer"
	case share(KindInteger)+share(KindDecimal) >= 0.98:
		return "decimal"
	case share(KindDatetime) >= 0.95:
		return "datetime"
	case share(KindDate) >= 0.95:
		return "date"
	case share(KindEmail) >= 0.9:
		return "email"
	case share(KindUUID) >= 0.9:
		return "uuid"
	case share(KindURL) >= 0.9:
		return "url"
	case share(KindIP) >= 0.9:
		return "ip_address"
	case share(KindPhone) >= 0.9:
		return "phone"
	}
	if profile.Distinct <= 10 && profile.UniqueRate <= 0.5 && nonNull >= 8 {
		return "enum"
	}
	return "text"
}

func normalizeDeclared(declared string) string {
	lower := strings.ToLower(declared)
	switch {
	case strings.Contains(lower, "int"):
		return "integer"
	case strings.Contains(lower, "decimal"), strings.Contains(lower, "numeric"),
		strings.Contains(lower, "float"), strings.Contains(lower, "double"), strings.Contains(lower, "real"):
		return "decimal"
	case strings.Contains(lower, "bool"):
		return "boolean"
	case strings.Contains(lower, "timestamp"), strings.Contains(lower, "datetime"):
		return "datetime"
	case strings.Contains(lower, "date"):
		return "date"
	case strings.Contains(lower, "uuid"):
		return "uuid"
	default:
		return "text"
	}
}

func patterns(kinds map[Kind]int, nonNull int) []string {
	if nonNull == 0 {
		return nil
	}
	var out []string
	for _, kind := range []Kind{KindEmail, KindUUID, KindURL, KindIP, KindPhone, KindDate, KindDatetime} {
		if float64(kinds[kind])/float64(nonNull) >= 0.5 {
			out = append(out, string(kind)+"_shape")
		}
	}
	return out
}

func topValues(values map[string]int, profile model.ColumnProfile) []model.ValueCount {
	if profile.Distinct == 0 || profile.Distinct > 12 {
		return nil
	}
	out := make([]model.ValueCount, 0, len(values))
	for value, count := range values {
		out = append(out, model.ValueCount{Value: value, Count: count})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Value < out[j].Value
	})
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}

// Values returns the distinct non null values of one column, for
// overlap checks during lineage inference.
func Values(table model.Table, index int) map[string]bool {
	out := map[string]bool{}
	for _, row := range table.Rows {
		if row[index] != "" {
			out[row[index]] = true
		}
	}
	return out
}

func round4(value float64) float64 {
	return math.Round(value*10000) / 10000
}
