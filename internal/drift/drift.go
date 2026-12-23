// Package drift compares two glossary snapshots and grades each
// change, so a schema edit can be reviewed before it breaks readers.
package drift

import (
	"fmt"
	"math"
	"sort"

	"github.com/mekala27-45/schemaglossary/internal/model"
)

// Compare diffs an older glossary against a newer one.
func Compare(before, after model.Glossary) model.DriftReport {
	var changes []model.DriftChange
	beforeTables := indexTables(before)
	afterTables := indexTables(after)
	for name, oldTable := range beforeTables {
		newTable, ok := afterTables[name]
		if !ok {
			changes = append(changes, model.DriftChange{
				Table: name, Kind: "table_removed", Severity: "breaking",
				Detail: fmt.Sprintf("table %s with %d columns is gone", name, len(oldTable.Columns)),
			})
			continue
		}
		changes = append(changes, compareTable(oldTable, newTable)...)
	}
	for name, newTable := range afterTables {
		if _, ok := beforeTables[name]; !ok {
			changes = append(changes, model.DriftChange{
				Table: name, Kind: "table_added", Severity: "minor",
				Detail: fmt.Sprintf("table %s arrived with %d columns", name, len(newTable.Columns)),
			})
		}
	}
	sort.Slice(changes, func(i, j int) bool {
		if severityRank(changes[i].Severity) != severityRank(changes[j].Severity) {
			return severityRank(changes[i].Severity) > severityRank(changes[j].Severity)
		}
		if changes[i].Table != changes[j].Table {
			return changes[i].Table < changes[j].Table
		}
		if changes[i].Column != changes[j].Column {
			return changes[i].Column < changes[j].Column
		}
		return changes[i].Kind < changes[j].Kind
	})
	counts := map[string]int{"breaking": 0, "major": 0, "minor": 0}
	for _, change := range changes {
		counts[change.Severity]++
	}
	verdict := "stable"
	switch {
	case counts["breaking"] > 0:
		verdict = "breaking"
	case counts["major"] > 0:
		verdict = "major"
	case counts["minor"] > 0:
		verdict = "minor"
	}
	if changes == nil {
		changes = []model.DriftChange{}
	}
	return model.DriftReport{Verdict: verdict, Changes: changes, Counts: counts}
}

func indexTables(glossary model.Glossary) map[string]model.TableEntry {
	out := map[string]model.TableEntry{}
	for _, table := range glossary.Tables {
		out[table.Name] = table
	}
	return out
}

func compareTable(before, after model.TableEntry) []model.DriftChange {
	var changes []model.DriftChange
	beforeColumns := map[string]model.ColumnEntry{}
	for _, column := range before.Columns {
		beforeColumns[column.Profile.Name] = column
	}
	afterColumns := map[string]model.ColumnEntry{}
	for _, column := range after.Columns {
		afterColumns[column.Profile.Name] = column
	}
	for name, oldColumn := range beforeColumns {
		newColumn, ok := afterColumns[name]
		if !ok {
			changes = append(changes, model.DriftChange{
				Table: before.Name, Column: name, Kind: "column_removed", Severity: "breaking",
				Detail: fmt.Sprintf("column %s.%s (%s, %s) is gone", before.Name, name, oldColumn.Profile.Type, oldColumn.Meaning.Role),
			})
			continue
		}
		changes = append(changes, compareColumn(before.Name, oldColumn, newColumn)...)
	}
	for name, newColumn := range afterColumns {
		if _, ok := beforeColumns[name]; !ok {
			severity := "minor"
			if len(newColumn.PersonalData) > 0 {
				severity = "major"
			}
			changes = append(changes, model.DriftChange{
				Table: before.Name, Column: name, Kind: "column_added", Severity: severity,
				Detail: fmt.Sprintf("column %s.%s arrived as %s (%s)", before.Name, name, newColumn.Profile.Type, newColumn.Meaning.Role),
			})
		}
	}
	return changes
}

func compareColumn(table string, before, after model.ColumnEntry) []model.DriftChange {
	var changes []model.DriftChange
	name := before.Profile.Name
	add := func(kind, severity, detail string) {
		changes = append(changes, model.DriftChange{Table: table, Column: name, Kind: kind, Severity: severity, Detail: detail})
	}
	if before.Profile.Type != after.Profile.Type {
		severity := "major"
		if widening(before.Profile.Type, after.Profile.Type) {
			severity = "minor"
		}
		add("type_changed", severity, fmt.Sprintf("type moved from %s to %s", before.Profile.Type, after.Profile.Type))
	}
	if before.Meaning.Role != after.Meaning.Role {
		add("meaning_changed", "major", fmt.Sprintf("inferred role moved from %s to %s", before.Meaning.Role, after.Meaning.Role))
	}
	if before.PrimaryKey != after.PrimaryKey {
		add("key_changed", "breaking", fmt.Sprintf("primary key reading moved from %v to %v", before.PrimaryKey, after.PrimaryKey))
	}
	if before.ForeignKeyOf != after.ForeignKeyOf && (before.ForeignKeyOf != "" || after.ForeignKeyOf != "") {
		add("reference_changed", "major", fmt.Sprintf("reference target moved from %q to %q", before.ForeignKeyOf, after.ForeignKeyOf))
	}
	if delta := after.Profile.NullRate - before.Profile.NullRate; math.Abs(delta) >= 0.1 {
		severity := "minor"
		if delta >= 0.25 {
			severity = "major"
		}
		add("null_rate_shift", severity, fmt.Sprintf("null rate moved from %.2f to %.2f", before.Profile.NullRate, after.Profile.NullRate))
	}
	if before.Profile.Distinct > 0 && after.Profile.Rows > 0 && before.Profile.Rows > 0 {
		beforeRatio := float64(before.Profile.Distinct) / float64(before.Profile.Rows)
		afterRatio := float64(after.Profile.Distinct) / float64(after.Profile.Rows)
		if math.Abs(afterRatio-beforeRatio) >= 0.3 {
			add("cardinality_shift", "minor", fmt.Sprintf("distinct share moved from %.2f to %.2f", beforeRatio, afterRatio))
		}
	}
	beforeFlags := flagCategories(before)
	afterFlags := flagCategories(after)
	for category := range afterFlags {
		if !beforeFlags[category] {
			add("personal_data_added", "major", "new personal data category "+category)
		}
	}
	for category := range beforeFlags {
		if !afterFlags[category] {
			add("personal_data_removed", "minor", "personal data category "+category+" no longer detected")
		}
	}
	return changes
}

func flagCategories(column model.ColumnEntry) map[string]bool {
	out := map[string]bool{}
	for _, flag := range column.PersonalData {
		out[flag.Category] = true
	}
	return out
}

func widening(from, to string) bool {
	return (from == "integer" && to == "decimal") ||
		(from == "date" && to == "datetime") ||
		(to == "text" && from != "text")
}

func severityRank(severity string) int {
	switch severity {
	case "breaking":
		return 3
	case "major":
		return 2
	default:
		return 1
	}
}
