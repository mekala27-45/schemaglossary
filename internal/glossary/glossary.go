// Package glossary assembles profile, meaning, personal data flags,
// and lineage hints into one finished data dictionary.
package glossary

import (
	"github.com/mekala27-45/schemaglossary/internal/infer"
	"github.com/mekala27-45/schemaglossary/internal/lineage"
	"github.com/mekala27-45/schemaglossary/internal/model"
	"github.com/mekala27-45/schemaglossary/internal/profile"
)

// Build profiles every table and returns the finished glossary.
// Frequent values are stripped from any column with a personal data
// flag so raw personal values never reach an export.
func Build(tables []model.Table) model.Glossary {
	entries := make([]model.TableEntry, len(tables))
	flagged := 0
	columns := 0
	for ti, table := range tables {
		entry := model.TableEntry{Name: table.Name, Rows: len(table.Rows)}
		for ci := range table.Columns {
			measured := profile.Column(table, ci)
			meaning := infer.Meaning(table, ci, measured)
			flags := infer.PersonalData(table, ci, measured, meaning)
			if len(flags) > 0 {
				measured.TopValues = nil
				flagged++
			}
			columns++
			entry.Columns = append(entry.Columns, model.ColumnEntry{
				Profile:      measured,
				Meaning:      meaning,
				PersonalData: flags,
				PrimaryKey:   infer.IsPrimaryKey(table, measured, meaning),
			})
		}
		entries[ti] = entry
	}
	hints := lineage.Hints(tables, entries)
	// Stamp the strongest hint back onto each foreign key column.
	for _, hint := range hints {
		for ti := range entries {
			if entries[ti].Name != hint.FromTable {
				continue
			}
			for ci := range entries[ti].Columns {
				column := &entries[ti].Columns[ci]
				if column.Profile.Name == hint.FromColumn && column.ForeignKeyOf == "" {
					column.ForeignKeyOf = hint.ToTable + "." + hint.ToColumn
				}
			}
		}
	}
	return model.Glossary{
		Tables: entries, Lineage: hints,
		TableCount: len(entries), ColumnCount: columns, FlaggedCount: flagged,
	}
}
