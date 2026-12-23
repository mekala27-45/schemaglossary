package drift

import (
	"testing"

	"github.com/mekala27-45/schemaglossary/internal/glossary"
	"github.com/mekala27-45/schemaglossary/internal/model"
	"github.com/mekala27-45/schemaglossary/internal/sample"
)

func TestSampleDriftBreaking(t *testing.T) {
	report := Compare(glossary.Build(sample.Tables()), glossary.Build(sample.DriftedTables()))
	if report.Verdict != "breaking" || report.Counts["breaking"] != 1 {
		t.Fatalf("drift wrong %+v", report)
	}
}

func TestIdenticalStable(t *testing.T) {
	built := glossary.Build(sample.Tables())
	report := Compare(built, built)
	if report.Verdict != "stable" || len(report.Changes) != 0 {
		t.Fatalf("identical drift wrong %+v", report)
	}
}

func TestTableRemovedBreaking(t *testing.T) {
	before := model.Glossary{Tables: []model.TableEntry{{Name: "gone", Columns: []model.ColumnEntry{{Profile: model.ColumnProfile{Name: "id"}}}}}}
	report := Compare(before, model.Glossary{})
	if report.Verdict != "breaking" || len(report.Changes) != 1 {
		t.Fatalf("table removal wrong %+v", report)
	}
}
