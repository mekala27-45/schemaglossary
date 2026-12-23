// Package export renders a glossary and a drift report as Markdown,
// escaped HTML with no scripts, and JSON.
package export

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"

	"github.com/mekala27-45/schemaglossary/internal/model"
)

// JSON renders any report value as indented JSON.
func JSON(value any) (string, error) {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return "", err
	}
	return string(encoded) + "\n", nil
}

// Markdown renders the glossary as a readable data dictionary.
func Markdown(glossary model.Glossary) string {
	var b strings.Builder
	b.WriteString("# Data dictionary\n\n")
	fmt.Fprintf(&b, "%d tables, %d columns, %d columns flagged for personal data.\n\n",
		glossary.TableCount, glossary.ColumnCount, glossary.FlaggedCount)
	for _, table := range glossary.Tables {
		fmt.Fprintf(&b, "## %s\n\n%d rows profiled.\n\n", table.Name, table.Rows)
		b.WriteString("| Column | Type | Role | Confidence | Null rate | Distinct | Personal data |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
		for _, column := range table.Columns {
			fmt.Fprintf(&b, "| %s | %s | %s | %.2f | %.2f | %d | %s |\n",
				cell(column.Profile.Name), column.Profile.Type, column.Meaning.Role,
				column.Meaning.Confidence, column.Profile.NullRate, column.Profile.Distinct,
				cell(flagSummary(column)))
		}
		b.WriteString("\n")
		for _, column := range table.Columns {
			fmt.Fprintf(&b, "- **%s**: %s Evidence: %s.\n",
				column.Profile.Name, column.Meaning.Description, strings.Join(column.Meaning.Evidence, "; "))
			if column.ForeignKeyOf != "" {
				fmt.Fprintf(&b, "  References %s.\n", column.ForeignKeyOf)
			}
			for _, flag := range column.PersonalData {
				fmt.Fprintf(&b, "  Personal data: %s (%s). Basis: %s. Handling: %s.\n",
					flag.Category, flag.Severity, flag.Basis, flag.Handling)
			}
		}
		b.WriteString("\n")
	}
	if len(glossary.Lineage) > 0 {
		b.WriteString("## Lineage hints\n\n")
		for _, hint := range glossary.Lineage {
			fmt.Fprintf(&b, "- %s.%s -> %s.%s (%s, confidence %.2f). Evidence: %s.\n",
				hint.FromTable, hint.FromColumn, hint.ToTable, hint.ToColumn,
				hint.Cardinality, hint.Confidence, strings.Join(hint.Evidence, "; "))
		}
	}
	return b.String()
}

// HTML renders the glossary as one escaped page with no scripts.
func HTML(glossary model.Glossary) string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<title>Data dictionary</title>\n")
	b.WriteString("<style>body{font-family:system-ui,sans-serif;margin:2rem;color:#17202a}" +
		"table{border-collapse:collapse;margin:1rem 0}th,td{border:1px solid #c9d2dc;padding:.4rem .6rem;text-align:left}" +
		"th{background:#eef3f8}.flag{color:#9c2b2e;font-weight:600}</style>\n</head>\n<body>\n")
	b.WriteString("<h1>Data dictionary</h1>\n")
	fmt.Fprintf(&b, "<p>%d tables, %d columns, %d columns flagged for personal data.</p>\n",
		glossary.TableCount, glossary.ColumnCount, glossary.FlaggedCount)
	for _, table := range glossary.Tables {
		fmt.Fprintf(&b, "<h2>%s</h2>\n<p>%d rows profiled.</p>\n", html.EscapeString(table.Name), table.Rows)
		b.WriteString("<table>\n<tr><th>Column</th><th>Type</th><th>Role</th><th>Confidence</th><th>Description</th><th>Personal data</th></tr>\n")
		for _, column := range table.Columns {
			flags := html.EscapeString(flagSummary(column))
			if flags != "" {
				flags = "<span class=\"flag\">" + flags + "</span>"
			}
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%.2f</td><td>%s</td><td>%s</td></tr>\n",
				html.EscapeString(column.Profile.Name), html.EscapeString(column.Profile.Type),
				html.EscapeString(column.Meaning.Role), column.Meaning.Confidence,
				html.EscapeString(column.Meaning.Description), flags)
		}
		b.WriteString("</table>\n")
	}
	if len(glossary.Lineage) > 0 {
		b.WriteString("<h2>Lineage hints</h2>\n<ul>\n")
		for _, hint := range glossary.Lineage {
			fmt.Fprintf(&b, "<li>%s.%s -&gt; %s.%s (%s, confidence %.2f)</li>\n",
				html.EscapeString(hint.FromTable), html.EscapeString(hint.FromColumn),
				html.EscapeString(hint.ToTable), html.EscapeString(hint.ToColumn),
				html.EscapeString(hint.Cardinality), hint.Confidence)
		}
		b.WriteString("</ul>\n")
	}
	b.WriteString("</body>\n</html>\n")
	return b.String()
}

// DriftMarkdown renders a drift report.
func DriftMarkdown(report model.DriftReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Schema drift: %s\n\n", report.Verdict)
	fmt.Fprintf(&b, "Breaking %d, major %d, minor %d.\n\n",
		report.Counts["breaking"], report.Counts["major"], report.Counts["minor"])
	if len(report.Changes) == 0 {
		b.WriteString("No changes detected.\n")
	}
	for _, change := range report.Changes {
		target := change.Table
		if change.Column != "" {
			target += "." + change.Column
		}
		fmt.Fprintf(&b, "- [%s] %s %s: %s\n", change.Severity, change.Kind, target, change.Detail)
	}
	return b.String()
}

func flagSummary(column model.ColumnEntry) string {
	var parts []string
	for _, flag := range column.PersonalData {
		parts = append(parts, flag.Category+" ("+flag.Severity+")")
	}
	return strings.Join(parts, ", ")
}

func cell(value string) string {
	return strings.ReplaceAll(value, "|", "\\|")
}
