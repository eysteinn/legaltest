package ingest

import "testing"

func TestIsTexasCourt(t *testing.T) {
	cases := []struct {
		id   string
		want bool
	}{
		{"tex", true},
		{"texapp", true},
		{"txnd", true},
		{"txsd", true},
		{"ny", false},
		{"ca9", false},
	}
	for _, tc := range cases {
		if got := IsTexasCourt(tc.id); got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.id, got, tc.want)
		}
	}
}
