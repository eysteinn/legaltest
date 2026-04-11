package ingest

import "testing"

func TestSnapshotFromOpinionsPath(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"opinions-2026-03-31.csv.bz2", "2026-03-31"},
		{"/data/opinions-2026-03-31.csv.bz2", "2026-03-31"},
		{"opinions.csv.bz2", ""},
		{"clusters-2026-03-31.csv.bz2", ""},
	}
	for _, tc := range cases {
		if got := snapshotFromOpinionsPath(tc.path); got != tc.want {
			t.Fatalf("%q: got %q want %q", tc.path, got, tc.want)
		}
	}
}
