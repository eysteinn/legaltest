package ingest

import (
	"compress/bzip2"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"
)

// BZ2CSV streams a bzip2-compressed CSV. CompressedBytesRead tracks how many
// compressed bytes have been consumed from the .bz2 file.
type BZ2CSV struct {
	CSV            *csv.Reader
	File           *os.File // nil when using external decompressor
	CompressedSize int64
	cr             *compressedReader // nil when using external decompressor
	cmd            *exec.Cmd        // non-nil when using lbzip2/pbzip2
	cmdStdout      io.ReadCloser    // non-nil when using external decompressor
}

// CompressedBytesRead returns bytes consumed from the compressed file so far.
// When using an external decompressor, this is estimated from the file position.
func (b *BZ2CSV) CompressedBytesRead() int64 {
	if b == nil {
		return 0
	}
	if b.cr != nil {
		return b.cr.n
	}
	if b.File != nil {
		pos, err := b.File.Seek(0, io.SeekCurrent)
		if err == nil {
			return pos
		}
	}
	return 0
}

// Close releases all resources (file handles, child processes).
func (b *BZ2CSV) Close() {
	if b.cmdStdout != nil {
		_ = b.cmdStdout.Close()
	}
	if b.cmd != nil {
		_ = b.cmd.Wait()
	}
	if b.File != nil {
		_ = b.File.Close()
	}
}

type compressedReader struct {
	r io.Reader
	n int64
}

func (c *compressedReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// FmtCompressedProgress formats compressed-file byte progress for log lines.
func FmtCompressedProgress(read, total int64) string {
	if total > 0 {
		pct := 100.0 * float64(read) / float64(total)
		return fmt.Sprintf("compressed_bytes=%d/%d (%.1f%%)", read, total, pct)
	}
	return fmt.Sprintf("compressed_bytes=%d", read)
}

// findParallelBzip2 returns the path to lbzip2 or pbzip2 if available.
func findParallelBzip2() string {
	for _, name := range []string{"lbzip2", "pbzip2"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

// OpenBZ2CSV opens a bzip2-compressed CSV and returns a reader that streams
// row-by-row. If lbzip2 or pbzip2 is available on PATH, it uses the external
// tool for multi-threaded decompression (3-6x faster). Otherwise falls back
// to Go's single-threaded compress/bzip2.
func OpenBZ2CSV(path string) (*BZ2CSV, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	compressedSize := fi.Size()

	if tool := findParallelBzip2(); tool != "" {
		return openBZ2External(path, tool, compressedSize)
	}
	return openBZ2Go(path, compressedSize)
}

func openBZ2External(path, tool string, compressedSize int64) (*BZ2CSV, error) {
	// Open the file separately so we can track read position for progress.
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(tool, "-dc")
	cmd.Stdin = f
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("pipe %s: %w", tool, err)
	}
	if err := cmd.Start(); err != nil {
		f.Close()
		return nil, fmt.Errorf("start %s: %w", tool, err)
	}

	cr := csv.NewReader(stdout)
	cr.ReuseRecord = true
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true

	log.Printf("ingest: using %s for parallel bzip2 decompression", tool)
	return &BZ2CSV{
		CSV:            cr,
		File:           f,
		CompressedSize: compressedSize,
		cmd:            cmd,
		cmdStdout:      stdout,
	}, nil
}

func openBZ2Go(path string, compressedSize int64) (*BZ2CSV, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	counter := &compressedReader{r: f}
	br := bzip2.NewReader(counter)
	cr := csv.NewReader(br)
	cr.ReuseRecord = true
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	return &BZ2CSV{
		CSV:            cr,
		File:           f,
		CompressedSize: compressedSize,
		cr:             counter,
	}, nil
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

// MustColumn returns the column index or an error if the column is missing.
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
