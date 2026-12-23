// Command schemaglossary builds a data dictionary from table files:
// schema profiling, column meaning with evidence, personal data flags,
// lineage join hints, glossary export, and drift comparison.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mekala27-45/schemaglossary/internal/drift"
	"github.com/mekala27-45/schemaglossary/internal/eval"
	"github.com/mekala27-45/schemaglossary/internal/export"
	"github.com/mekala27-45/schemaglossary/internal/glossary"
	"github.com/mekala27-45/schemaglossary/internal/ingest"
	"github.com/mekala27-45/schemaglossary/internal/model"
	"github.com/mekala27-45/schemaglossary/internal/sample"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	switch args[0] {
	case "demo":
		return demo()
	case "eval":
		return runEval()
	case "profile":
		return profile(args[1:])
	case "drift":
		return runDrift(args[1:])
	default:
		usage()
		return 2
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: schemaglossary <demo|eval|profile|drift>")
	fmt.Fprintln(os.Stderr, "  profile [--format text|md|html|json] [--out dir] file...")
	fmt.Fprintln(os.Stderr, "  drift [--format text|md|json] --before file --after file")
	fmt.Fprintln(os.Stderr, "  a file may be name=path to set the table name")
}

func demo() int {
	built := glossary.Build(sample.Tables())
	printSummary(built)
	fmt.Println()
	report := drift.Compare(built, glossary.Build(sample.DriftedTables()))
	fmt.Print(export.DriftMarkdown(report))
	return 0
}

func printSummary(built model.Glossary) {
	fmt.Printf("Data dictionary: %d tables, %d columns, %d flagged for personal data\n\n",
		built.TableCount, built.ColumnCount, built.FlaggedCount)
	for _, table := range built.Tables {
		fmt.Printf("%s (%d rows)\n", table.Name, table.Rows)
		for _, column := range table.Columns {
			flags := ""
			if len(column.PersonalData) > 0 {
				var categories []string
				for _, flag := range column.PersonalData {
					categories = append(categories, flag.Category)
				}
				flags = "  personal data: " + strings.Join(categories, ", ")
			}
			fmt.Printf("  %-14s %-9s %-16s confidence %.2f%s\n",
				column.Profile.Name, column.Profile.Type, column.Meaning.Role,
				column.Meaning.Confidence, flags)
		}
		fmt.Println()
	}
	if len(built.Lineage) > 0 {
		fmt.Println("Lineage hints")
		for _, hint := range built.Lineage {
			fmt.Printf("  %s.%s -> %s.%s (%s, confidence %.2f)\n",
				hint.FromTable, hint.FromColumn, hint.ToTable, hint.ToColumn,
				hint.Cardinality, hint.Confidence)
		}
	}
}

func runEval() int {
	results := eval.Run()
	for _, result := range results {
		status := "pass"
		if !result.Pass {
			status = "FAIL"
		}
		fmt.Printf("%s %s: %s\n", status, result.Name, result.Detail)
	}
	if !eval.Passed(results) {
		return 1
	}
	fmt.Printf("eval gates pass: %d of %d\n", len(results), len(results))
	return 0
}

type fileList []string

func (f *fileList) String() string { return strings.Join(*f, ",") }
func (f *fileList) Set(value string) error {
	*f = append(*f, value)
	return nil
}

func loadTables(specs []string) ([]model.Table, error) {
	inputs := map[string][]byte{}
	var order []string
	for _, spec := range specs {
		name, path := spec, spec
		if idx := strings.Index(spec, "="); idx > 0 {
			name, path = spec[:idx], spec[idx+1:]
		} else {
			base := filepath.Base(path)
			name = strings.TrimSuffix(base, filepath.Ext(base))
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if _, exists := inputs[name]; exists {
			return nil, fmt.Errorf("duplicate input name %q", name)
		}
		inputs[name] = data
		order = append(order, name)
	}
	return ingest.ParseAll(inputs, order)
}

func profile(args []string) int {
	flags := flag.NewFlagSet("profile", flag.ContinueOnError)
	format := flags.String("format", "text", "text, md, html, or json")
	out := flags.String("out", "", "directory for glossary.md, glossary.html, glossary.json")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() == 0 {
		usage()
		return 2
	}
	tables, err := loadTables(flags.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	built := glossary.Build(tables)
	if *out != "" {
		if err := writeReports(*out, built); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		fmt.Printf("wrote glossary.md, glossary.html, glossary.json to %s\n", *out)
		return 0
	}
	switch *format {
	case "text":
		printSummary(built)
	case "md":
		fmt.Print(export.Markdown(built))
	case "html":
		fmt.Print(export.HTML(built))
	case "json":
		rendered, err := export.JSON(built)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		fmt.Print(rendered)
	default:
		fmt.Fprintf(os.Stderr, "unknown format %q\n", *format)
		return 2
	}
	return 0
}

func writeReports(dir string, built model.Glossary) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	rendered, err := export.JSON(built)
	if err != nil {
		return err
	}
	files := map[string]string{
		"glossary.md":   export.Markdown(built),
		"glossary.html": export.HTML(built),
		"glossary.json": rendered,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func runDrift(args []string) int {
	flags := flag.NewFlagSet("drift", flag.ContinueOnError)
	format := flags.String("format", "text", "text, md, or json")
	var before, after fileList
	flags.Var(&before, "before", "older table file, repeatable")
	flags.Var(&after, "after", "newer table file, repeatable")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if len(before) == 0 || len(after) == 0 {
		usage()
		return 2
	}
	beforeTables, err := loadTables(before)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	afterTables, err := loadTables(after)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	report := drift.Compare(glossary.Build(beforeTables), glossary.Build(afterTables))
	switch *format {
	case "text", "md":
		fmt.Print(export.DriftMarkdown(report))
	case "json":
		rendered, err := export.JSON(report)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		fmt.Print(rendered)
	default:
		fmt.Fprintf(os.Stderr, "unknown format %q\n", *format)
		return 2
	}
	if report.Verdict == "breaking" {
		return 1
	}
	return 0
}
