// Package model holds the shared types for a profiled data dictionary.
package model

// Table is one input table before profiling. Rows hold raw cell text.
// An empty cell is a null. Declared carries schema facts when the input
// was a schema description instead of data rows.
type Table struct {
	Name     string
	Columns  []string
	Rows     [][]string
	Declared map[string]DeclaredColumn
}

// DeclaredColumn is one column fact from a schema description input.
type DeclaredColumn struct {
	Type       string `json:"type,omitempty"`
	Nullable   *bool  `json:"nullable,omitempty"`
	PrimaryKey bool   `json:"primary_key,omitempty"`
	References string `json:"references,omitempty"`
	Comment    string `json:"comment,omitempty"`
}

// ValueCount is one frequent value with its count. Values are only kept
// for low cardinality columns that carry no personal data flag.
type ValueCount struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// ColumnProfile is the measured shape of one column.
type ColumnProfile struct {
	Name         string       `json:"name"`
	Type         string       `json:"type"`
	DeclaredType string       `json:"declared_type,omitempty"`
	Rows         int          `json:"rows"`
	Nulls        int          `json:"nulls"`
	NullRate     float64      `json:"null_rate"`
	Distinct     int          `json:"distinct"`
	UniqueRate   float64      `json:"unique_rate"`
	MinLength    int          `json:"min_length"`
	MaxLength    int          `json:"max_length"`
	MeanLength   float64      `json:"mean_length"`
	NumericMin   *float64     `json:"numeric_min,omitempty"`
	NumericMax   *float64     `json:"numeric_max,omitempty"`
	NumericMean  *float64     `json:"numeric_mean,omitempty"`
	TopValues    []ValueCount `json:"top_values,omitempty"`
	Patterns     []string     `json:"patterns,omitempty"`
}

// Meaning is the inferred business meaning of one column, with the
// evidence behind it and a confidence score between 0 and 1.
type Meaning struct {
	Role        string   `json:"role"`
	Description string   `json:"description"`
	Confidence  float64  `json:"confidence"`
	Evidence    []string `json:"evidence"`
}

// PersonalData is one personal data flag on a column.
type PersonalData struct {
	Category string `json:"category"`
	Severity string `json:"severity"`
	Basis    string `json:"basis"`
	Handling string `json:"handling"`
}

// ColumnEntry is one finished glossary entry.
type ColumnEntry struct {
	Profile      ColumnProfile  `json:"profile"`
	Meaning      Meaning        `json:"meaning"`
	PersonalData []PersonalData `json:"personal_data,omitempty"`
	PrimaryKey   bool           `json:"primary_key"`
	ForeignKeyOf string         `json:"foreign_key_of,omitempty"`
}

// TableEntry is one finished glossary table.
type TableEntry struct {
	Name    string        `json:"name"`
	Rows    int           `json:"rows"`
	Columns []ColumnEntry `json:"columns"`
}

// LineageHint is one likely join between two columns.
type LineageHint struct {
	FromTable   string   `json:"from_table"`
	FromColumn  string   `json:"from_column"`
	ToTable     string   `json:"to_table"`
	ToColumn    string   `json:"to_column"`
	Cardinality string   `json:"cardinality"`
	Confidence  float64  `json:"confidence"`
	Overlap     *float64 `json:"value_overlap,omitempty"`
	Evidence    []string `json:"evidence"`
}

// Glossary is the full data dictionary for a set of tables.
type Glossary struct {
	Tables       []TableEntry  `json:"tables"`
	Lineage      []LineageHint `json:"lineage,omitempty"`
	TableCount   int           `json:"table_count"`
	ColumnCount  int           `json:"column_count"`
	FlaggedCount int           `json:"personal_data_columns"`
}

// DriftChange is one difference between two glossary snapshots.
type DriftChange struct {
	Table    string `json:"table"`
	Column   string `json:"column,omitempty"`
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	Detail   string `json:"detail"`
}

// DriftReport compares an older glossary against a newer one.
type DriftReport struct {
	Verdict string         `json:"verdict"`
	Changes []DriftChange  `json:"changes"`
	Counts  map[string]int `json:"counts_by_severity"`
}
