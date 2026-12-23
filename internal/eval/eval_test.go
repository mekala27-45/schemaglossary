package eval

import "testing"

func TestGatesPass(t *testing.T) {
	results := Run()
	for _, result := range results {
		if !result.Pass {
			t.Errorf("gate %s failed: %s", result.Name, result.Detail)
		}
	}
	if len(results) < 9 {
		t.Fatalf("only %d gates", len(results))
	}
}
