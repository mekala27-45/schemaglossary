package glossary

import (
	"strings"
	"testing"

	"github.com/mekala27-45/schemaglossary/internal/export"
	"github.com/mekala27-45/schemaglossary/internal/sample"
)

func TestBuildSample(t *testing.T) {
	built := Build(sample.Tables())
	if built.TableCount != 3 || built.ColumnCount != 24 || built.FlaggedCount != 3 {
		t.Fatalf("counts wrong %+v", built)
	}
	if len(built.Lineage) != 2 {
		t.Fatalf("lineage wrong %+v", built.Lineage)
	}
	for _, table := range built.Tables {
		for _, column := range table.Columns {
			if column.Meaning.Confidence <= 0 || len(column.Meaning.Evidence) == 0 {
				t.Fatalf("meaning lacks evidence %+v", column.Meaning)
			}
			if len(column.PersonalData) > 0 && len(column.Profile.TopValues) > 0 {
				t.Fatalf("flagged column keeps values %s.%s", table.Name, column.Profile.Name)
			}
		}
	}
}

func TestExportsEscapeAndHideFlaggedValues(t *testing.T) {
	built := Build(sample.Tables())
	markdown := export.Markdown(built)
	page := export.HTML(built)
	rendered, err := export.JSON(built)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"md": markdown, "html": page, "json": rendered} {
		if strings.Contains(content, "@example.com") {
			t.Fatalf("%s export leaks a flagged value", name)
		}
	}
	if !strings.Contains(page, "orders.customer_id") || strings.Contains(page, "<script") {
		t.Fatal("html export wrong")
	}
}
