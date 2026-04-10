package ingest

import (
	"compress/bzip2"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strings"
)

// OpenBZ2CSV opens a bzip2-compressed CSV and returns a csv.Reader that streams row-by-row
// without loading the full decompressed content into memory.
func OpenBZ2CSV(path string) (*csv.Reader, *os.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	br := bzip2.NewReader(f)
	cr := csv.NewReader(br)
	cr.ReuseRecord = true
	cr.FieldsPerRecord = -1
	return cr, f, nil
}

// ColumnIndex returns the index of a column by header name (case-insensitive), or -1.
func ColumnIndex(header []string, name string) int {
	name = strings.TrimSpace(name)
	for i, h := range header {
		if strings.EqualFold(strings.TrimSpace(h), name) {
			return i
		}
	}
	return -1
}

// MustColumn returns the column index or panics with a clear error via fmt.
func MustColumn(header []string, name string) (int, error) {
	i := ColumnIndex(header, name)
	if i < 0 {
		return -1, fmt.Errorf("missing column %q in CSV header", name)
	}
	return i, nil
}

// DrainReader skips remaining bytes (e.g. to ensure underlying file state is consistent).
func DrainReader(r io.Reader) {
	_, _ = io.Copy(io.Discard, r)
}
