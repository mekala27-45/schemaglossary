package ingest

import "testing"

func TestParseCSV(t *testing.T) {
	tables, err := Parse("people", []byte("id,name\n1,Maya\n2,\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 1 || tables[0].Name != "people" || len(tables[0].Rows) != 2 || tables[0].Rows[1][1] != "" {
		t.Fatalf("unexpected tables %+v", tables)
	}
}

func TestParseTSV(t *testing.T) {
	tables, err := Parse("t", []byte("id\tname\n1\tMaya\n"))
	if err != nil || tables[0].Columns[1] != "name" {
		t.Fatalf("tsv failed: %v %+v", err, tables)
	}
}

func TestParseJSONRowsSparseKeys(t *testing.T) {
	tables, err := Parse("t", []byte(`[{"id":1,"name":"Maya"},{"id":2,"city":"Austin"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(tables[0].Columns) != 3 || tables[0].Rows[0][1] != "" && tables[0].Columns[1] == "city" {
		t.Fatalf("sparse keys mishandled %+v", tables[0])
	}
}

func TestParseSchemaDeclared(t *testing.T) {
	tables, err := Parse("s", []byte(`{"tables":[{"name":"books","columns":[{"name":"book_id","type":"bigint","primary_key":true}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if !tables[0].Declared["book_id"].PrimaryKey {
		t.Fatal("declared key lost")
	}
}

func TestRefusalsListProblems(t *testing.T) {
	for _, data := range []string{"id,id\n1,2\n", "id,name\n1\n", "", `{"nope":1}`, `[]`} {
		if _, err := Parse("bad", []byte(data)); err == nil {
			t.Fatalf("expected refusal for %q", data)
		}
	}
}

func TestParseAllDuplicateTables(t *testing.T) {
	_, err := ParseAll(map[string][]byte{"a": []byte("id\n1\n"), "b": []byte(`{"table":"a","rows":[{"id":1}]}`)}, []string{"a", "b"})
	if err == nil {
		t.Fatal("expected duplicate table refusal")
	}
}
