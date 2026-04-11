package ingest

import (
	"testing"
)

func TestParseIngestStates(t *testing.T) {
	t.Parallel()
	m, label, err := ParseIngestStates("")
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 3 || label == "" {
		t.Fatalf("empty: got %d keys label=%q", len(m), label)
	}
	for _, c := range []string{"TX", "FL", "CA"} {
		if _, ok := m[c]; !ok {
			t.Fatalf("missing %s", c)
		}
	}

	m, label, err = ParseIngestStates("tx")
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 1 || label != "TX" {
		t.Fatalf("tx: %#v label=%q", m, label)
	}

	m, label, err = ParseIngestStates("CA, TX")
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 2 || label != "CA, TX" {
		t.Fatalf("CA, TX: %#v label=%q", m, label)
	}

	_, _, err = ParseIngestStates("NY")
	if err == nil {
		t.Fatal("expected error for NY")
	}
}
