// Package ingest reads tables from CSV, TSV, JSON row lists, and JSON
// schema descriptions. Invalid input is refused with every problem
// listed at once so a caller can fix the file in one pass.
package ingest

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/mekala27-45/schemaglossary/internal/model"
)

// Refusal carries every problem found in one input.
type Refusal struct {
	Problems []string
}

func (r *Refusal) Error() string {
	return "refused input: " + strings.Join(r.Problems, "; ")
}

// Parse reads one input. The format is picked from the first non space
// byte: a bracket or brace means JSON, anything else means delimited
// text. A tab in the header line means TSV, otherwise CSV.
func Parse(name string, data []byte) ([]model.Table, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, &Refusal{Problems: []string{"input is empty"}}
	}
	switch trimmed[0] {
	case '[', '{':
		return parseJSON(name, trimmed)
	default:
		return parseDelimited(name, data)
	}
}

// ParseAll reads several named inputs and refuses duplicate table names.
func ParseAll(inputs map[string][]byte, order []string) ([]model.Table, error) {
	var tables []model.Table
	seen := map[string]bool{}
	var problems []string
	for _, name := range order {
		parsed, err := Parse(name, inputs[name])
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		for _, table := range parsed {
			if seen[table.Name] {
				problems = append(problems, fmt.Sprintf("duplicate table name %q", table.Name))
				continue
			}
			seen[table.Name] = true
			tables = append(tables, table)
		}
	}
	if len(problems) > 0 {
		return nil, &Refusal{Problems: problems}
	}
	if len(tables) == 0 {
		return nil, &Refusal{Problems: []string{"no tables found"}}
	}
	return tables, nil
}

func parseDelimited(name string, data []byte) ([]model.Table, error) {
	firstLine := string(data)
	if idx := strings.IndexByte(firstLine, '\n'); idx >= 0 {
		firstLine = firstLine[:idx]
	}
	reader := csv.NewReader(bytes.NewReader(data))
	reader.TrimLeadingSpace = true
	if strings.Contains(firstLine, "\t") {
		reader.Comma = '\t'
	}
	records, err := reader.ReadAll()
	if err != nil {
		return nil, &Refusal{Problems: []string{fmt.Sprintf("delimited parse failed: %v", err)}}
	}
	if len(records) == 0 {
		return nil, &Refusal{Problems: []string{"no header row"}}
	}
	header := records[0]
	problems := checkColumns(header)
	rows := records[1:]
	// Drop one trailing empty record from a final blank line.
	if len(rows) > 0 && len(rows[len(rows)-1]) == 1 && strings.TrimSpace(rows[len(rows)-1][0]) == "" {
		rows = rows[:len(rows)-1]
	}
	for i, row := range rows {
		if len(row) != len(header) {
			problems = append(problems, fmt.Sprintf("row %d has %d cells, header has %d", i+2, len(row), len(header)))
		}
	}
	if len(problems) > 0 {
		return nil, &Refusal{Problems: problems}
	}
	clean := make([][]string, len(rows))
	for i, row := range rows {
		clean[i] = make([]string, len(row))
		for j, cell := range row {
			clean[i][j] = strings.TrimSpace(cell)
		}
	}
	return []model.Table{{Name: name, Columns: trimAll(header), Rows: clean}}, nil
}

func checkColumns(columns []string) []string {
	var problems []string
	if len(columns) == 0 {
		return []string{"table has no columns"}
	}
	seen := map[string]bool{}
	for i, column := range columns {
		name := strings.TrimSpace(column)
		if name == "" {
			problems = append(problems, fmt.Sprintf("column %d has an empty name", i+1))
			continue
		}
		if seen[name] {
			problems = append(problems, fmt.Sprintf("duplicate column name %q", name))
		}
		seen[name] = true
	}
	return problems
}

func trimAll(values []string) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = strings.TrimSpace(value)
	}
	return out
}

type schemaFile struct {
	Tables []schemaTable `json:"tables"`
}

type schemaTable struct {
	Name    string         `json:"name"`
	Columns []schemaColumn `json:"columns"`
}

type schemaColumn struct {
	Name string `json:"name"`
	model.DeclaredColumn
}

type rowsFile struct {
	Table string           `json:"table"`
	Rows  []map[string]any `json:"rows"`
}

func parseJSON(name string, data []byte) ([]model.Table, error) {
	if data[0] == '[' {
		var rows []map[string]any
		decoder := json.NewDecoder(bytes.NewReader(data))
		if err := decoder.Decode(&rows); err != nil {
			return nil, &Refusal{Problems: []string{fmt.Sprintf("json parse failed: %v", err)}}
		}
		table, err := tableFromRows(name, rows)
		if err != nil {
			return nil, err
		}
		return []model.Table{table}, nil
	}
	// Object form: schema description or named row list. Peek at keys.
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return nil, &Refusal{Problems: []string{fmt.Sprintf("json parse failed: %v", err)}}
	}
	if _, ok := keys["tables"]; ok {
		return parseSchema(data)
	}
	if _, ok := keys["rows"]; ok {
		var file rowsFile
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&file); err != nil {
			return nil, &Refusal{Problems: []string{fmt.Sprintf("json parse failed: %v", err)}}
		}
		tableName := file.Table
		if tableName == "" {
			tableName = name
		}
		table, err := tableFromRows(tableName, file.Rows)
		if err != nil {
			return nil, err
		}
		return []model.Table{table}, nil
	}
	return nil, &Refusal{Problems: []string{"json object needs a tables key for a schema or a rows key for data"}}
}

func parseSchema(data []byte) ([]model.Table, error) {
	var file schemaFile
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return nil, &Refusal{Problems: []string{fmt.Sprintf("schema parse failed: %v", err)}}
	}
	var problems []string
	if len(file.Tables) == 0 {
		problems = append(problems, "schema lists no tables")
	}
	seenTables := map[string]bool{}
	var tables []model.Table
	for _, entry := range file.Tables {
		if strings.TrimSpace(entry.Name) == "" {
			problems = append(problems, "schema table with empty name")
			continue
		}
		if seenTables[entry.Name] {
			problems = append(problems, fmt.Sprintf("duplicate table name %q", entry.Name))
		}
		seenTables[entry.Name] = true
		names := make([]string, len(entry.Columns))
		declared := map[string]model.DeclaredColumn{}
		for i, column := range entry.Columns {
			names[i] = column.Name
			declared[column.Name] = column.DeclaredColumn
		}
		problems = append(problems, prefixProblems(entry.Name, checkColumns(names))...)
		tables = append(tables, model.Table{Name: entry.Name, Columns: names, Declared: declared})
	}
	if len(problems) > 0 {
		return nil, &Refusal{Problems: problems}
	}
	return tables, nil
}

func prefixProblems(table string, problems []string) []string {
	out := make([]string, len(problems))
	for i, problem := range problems {
		out[i] = table + ": " + problem
	}
	return out
}

func tableFromRows(name string, rows []map[string]any) (model.Table, error) {
	if len(rows) == 0 {
		return model.Table{}, &Refusal{Problems: []string{fmt.Sprintf("table %q has no rows, columns cannot be inferred", name)}}
	}
	// Column order follows first appearance across rows, scanning each
	// row in sorted key order so the result is deterministic.
	var columns []string
	seen := map[string]bool{}
	for _, row := range rows {
		keys := make([]string, 0, len(row))
		for key := range row {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if !seen[key] {
				seen[key] = true
				columns = append(columns, key)
			}
		}
	}
	if problems := checkColumns(columns); len(problems) > 0 {
		return model.Table{}, &Refusal{Problems: problems}
	}
	cells := make([][]string, len(rows))
	for i, row := range rows {
		cells[i] = make([]string, len(columns))
		for j, column := range columns {
			cells[i][j] = cellText(row[column])
		}
	}
	return model.Table{Name: name, Columns: columns, Rows: cells}, nil
}

func cellText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(typed)
	case bool:
		return strconv.FormatBool(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return fmt.Sprintf("%v", typed)
		}
		return string(encoded)
	}
}

// ReadAll is a small helper for callers holding an io.Reader.
func ReadAll(reader io.Reader) ([]byte, error) {
	return io.ReadAll(reader)
}
