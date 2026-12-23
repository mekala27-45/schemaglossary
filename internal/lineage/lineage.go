// Package lineage finds likely joins between tables from declared
// references, key naming, uniqueness, type fit, and value overlap.
package lineage

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/mekala27-45/schemaglossary/internal/infer"
	"github.com/mekala27-45/schemaglossary/internal/model"
	"github.com/mekala27-45/schemaglossary/internal/profile"
)

type columnRef struct {
	tableIndex  int
	columnIndex int
	table       string
	entry       model.ColumnEntry
	values      map[string]bool
}

// Hints returns ranked join hints across the given tables. Entries must
// line up with tables by position.
func Hints(tables []model.Table, entries []model.TableEntry) []model.LineageHint {
	var columns []columnRef
	for ti, table := range tables {
		for ci := range table.Columns {
			columns = append(columns, columnRef{
				tableIndex: ti, columnIndex: ci, table: table.Name,
				entry: entries[ti].Columns[ci], values: profile.Values(table, ci),
			})
		}
	}
	var hints []model.LineageHint
	for _, from := range columns {
		for _, to := range columns {
			if from.tableIndex == to.tableIndex {
				continue
			}
			if hint, ok := score(tables[from.tableIndex], from, to); ok {
				hints = append(hints, hint)
			}
		}
	}
	sort.Slice(hints, func(i, j int) bool {
		if hints[i].Confidence != hints[j].Confidence {
			return hints[i].Confidence > hints[j].Confidence
		}
		if hints[i].FromTable != hints[j].FromTable {
			return hints[i].FromTable < hints[j].FromTable
		}
		if hints[i].FromColumn != hints[j].FromColumn {
			return hints[i].FromColumn < hints[j].FromColumn
		}
		return hints[i].ToTable < hints[j].ToTable
	})
	return hints
}

func score(fromTable model.Table, from, to columnRef) (model.LineageHint, bool) {
	fromName := strings.ToLower(from.entry.Profile.Name)
	toName := strings.ToLower(to.entry.Profile.Name)
	declared := fromTable.Declared[from.entry.Profile.Name].References
	confidence := 0.0
	var evidence []string
	if declared != "" {
		parts := strings.SplitN(declared, ".", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], to.table) && strings.EqualFold(parts[1], to.entry.Profile.Name) {
			confidence = 0.98
			evidence = append(evidence, "schema declares the reference")
		} else {
			return model.LineageHint{}, false
		}
	} else {
		targetSingular := infer.Singular(to.table)
		nameMatch := false
		if strings.HasSuffix(fromName, "_id") {
			entity := strings.TrimSuffix(fromName, "_id")
			if entity == targetSingular && (toName == "id" || toName == entity+"_id") {
				nameMatch = true
				confidence += 0.55
				evidence = append(evidence, "column name points at the "+to.table+" key")
			}
		}
		if fromName == toName && fromName != "id" && to.entry.PrimaryKey {
			nameMatch = true
			confidence += 0.5
			evidence = append(evidence, "same key name on both tables")
		}
		if !nameMatch {
			return model.LineageHint{}, false
		}
		if from.entry.PrimaryKey && to.entry.PrimaryKey {
			// Two table keys sharing a name are not a join by themselves.
			return model.LineageHint{}, false
		}
		if to.entry.PrimaryKey {
			confidence += 0.2
			evidence = append(evidence, "target column reads as the table key")
		} else if to.entry.Profile.UniqueRate == 1 && to.entry.Profile.Rows >= 3 {
			confidence += 0.15
			evidence = append(evidence, "target values are distinct on every row")
		} else if to.entry.Profile.Rows > 0 {
			return model.LineageHint{}, false
		}
		if typeFits(from.entry.Profile.Type, to.entry.Profile.Type) {
			confidence += 0.1
			evidence = append(evidence, "types fit ("+from.entry.Profile.Type+" to "+to.entry.Profile.Type+")")
		} else {
			confidence -= 0.2
			evidence = append(evidence, "types differ ("+from.entry.Profile.Type+" to "+to.entry.Profile.Type+")")
		}
	}
	var overlap *float64
	if len(from.values) > 0 && len(to.values) > 0 {
		hits := 0
		for value := range from.values {
			if to.values[value] {
				hits++
			}
		}
		ratio := math.Round(float64(hits)/float64(len(from.values))*10000) / 10000
		overlap = &ratio
		evidence = append(evidence, fmt.Sprintf("%.0f percent of distinct values appear in the target", ratio*100))
		if declared == "" {
			confidence += ratio * 0.15
			if ratio < 0.5 {
				confidence -= 0.25
			}
		}
	}
	if confidence < 0.6 {
		return model.LineageHint{}, false
	}
	cardinality := "many_to_one"
	if from.entry.Profile.UniqueRate == 1 && from.entry.Profile.Rows >= 3 {
		cardinality = "one_to_one"
	}
	return model.LineageHint{
		FromTable: from.table, FromColumn: from.entry.Profile.Name,
		ToTable: to.table, ToColumn: to.entry.Profile.Name,
		Cardinality: cardinality,
		Confidence:  math.Round(math.Min(0.98, confidence)*100) / 100,
		Overlap:     overlap,
		Evidence:    evidence,
	}, true
}

func typeFits(from, to string) bool {
	if from == to || from == "unknown" || to == "unknown" {
		return true
	}
	numeric := map[string]bool{"integer": true, "decimal": true}
	return numeric[from] && numeric[to]
}
