package profile

import (
	"testing"

	"github.com/mekala27-45/schemaglossary/internal/model"
)

func TestClassifyShapes(t *testing.T) {
	cases := map[string]Kind{
		"42": KindInteger, "4.25": KindDecimal, "true": KindBoolean,
		"2026-10-01": KindDate, "2026-10-01 11:05:00": KindDatetime,
		"a@example.com": KindEmail, "https://example.com/x": KindURL,
		"10.0.0.7": KindIP, "+1 555 010 1000": KindPhone, "hello": KindText,
		"123-45-6789": KindText,
	}
	for value, want := range cases {
		if got := Classify(value); got != want {
			t.Errorf("Classify(%q)=%s want %s", value, got, want)
		}
	}
}

func TestColumnMeasures(t *testing.T) {
	table := model.Table{Name: "t", Columns: []string{"amount"}, Rows: [][]string{{"10.5"}, {"20.5"}, {""}, {"10.5"}}}
	measured := Column(table, 0)
	if measured.Type != "decimal" || measured.Nulls != 1 || measured.Distinct != 2 {
		t.Fatalf("unexpected profile %+v", measured)
	}
	if measured.NumericMean == nil || *measured.NumericMean != 13.8333 {
		t.Fatalf("mean wrong %+v", measured.NumericMean)
	}
}

func TestEnumAndTopValues(t *testing.T) {
	table := model.Table{Name: "t", Columns: []string{"status"}}
	for i := 0; i < 12; i++ {
		value := "paid"
		if i%3 == 0 {
			value = "shipped"
		}
		table.Rows = append(table.Rows, []string{value})
	}
	measured := Column(table, 0)
	if measured.Type != "enum" || len(measured.TopValues) != 2 || measured.TopValues[0].Value != "paid" {
		t.Fatalf("enum profile wrong %+v", measured)
	}
}

func TestCardChecksum(t *testing.T) {
	if !LooksLikeCard("4242424242424242") || LooksLikeCard("4242424242424241") {
		t.Fatal("luhn check wrong")
	}
}
