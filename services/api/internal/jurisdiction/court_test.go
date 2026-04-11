package jurisdiction

import "testing"

func TestStateFromCourtID(t *testing.T) {
	cases := []struct {
		id   string
		want string
	}{
		{"tex", "TX"},
		{"texapp", "TX"},
		{"txnd", "TX"},
		{"fla", "FL"},
		{"flsd", "FL"},
		{"fladistctapp", "FL"},
		{"cal", "CA"},
		{"calctapp", "CA"},
		{"cand", "CA"},
		{"caed", "CA"},
		{"ny", ""},
		{"ca9", ""},
		{"cadc", ""},
	}
	for _, tc := range cases {
		if got := StateFromCourtID(tc.id); got != tc.want {
			t.Fatalf("%q: got %q want %q", tc.id, got, tc.want)
		}
	}
}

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
		{"fla", false},
		{"ca9", false},
	}
	for _, tc := range cases {
		if got := IsTexasCourt(tc.id); got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.id, got, tc.want)
		}
	}
}
