package ingest

import (
	"strings"
	"testing"
)

func TestMarkupToPlain(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in, wantSub string
	}{
		{`<p>Hello <b>world</b></p>`, "Hello world"},
		{`<p>x</p><script>evil()</script><p>y</p>`, "x y"},
		{`plain`, "plain"},
	}
	for _, tc := range cases {
		got := markupToPlain(tc.in)
		if got != tc.wantSub {
			t.Errorf("markupToPlain(%q) = %q want %q", tc.in, got, tc.wantSub)
		}
	}
}

func TestXMLToPlain(t *testing.T) {
	t.Parallel()
	in := `<case><head>Title</head><body>Held: <em>affirmed</em>.</body></case>`
	got := xmlToPlain(in)
	if want := "Title Held: affirmed."; got != want {
		t.Errorf("xmlToPlain = %q want %q", got, want)
	}
}

func TestOpinionPlainTextForRow(t *testing.T) {
	t.Parallel()
	header := []string{
		"id", "plain_text", "html_with_citations", "html", "html_columbia",
		"html_lawbox", "html_anon_2020", "xml_harvard",
	}
	cols := opinionTextColsFromHeader(header)
	// plain wins
	rec := []string{"1", "alpha", `<p>beta</p>`, "", "", "", "", ""}
	if s, ok := opinionPlainTextForRow(rec, cols); !ok || s != "alpha" {
		t.Fatalf("plain: got %q ok=%v", s, ok)
	}
	// fallback html_with_citations
	rec = []string{"1", "  ", `<p>beta</p>`, "", "", "", "", ""}
	if s, ok := opinionPlainTextForRow(rec, cols); !ok || s != "beta" {
		t.Fatalf("html_with_citations: got %q ok=%v", s, ok)
	}
	// fallback html
	rec = []string{"1", "", "", `<div>gamma</div>`, "", "", "", ""}
	if s, ok := opinionPlainTextForRow(rec, cols); !ok || s != "gamma" {
		t.Fatalf("html: got %q ok=%v", s, ok)
	}
	// fallback xml
	rec = []string{"1", "", "", "", "", "", "", `<a>x</a>`}
	if s, ok := opinionPlainTextForRow(rec, cols); !ok || s != "x" {
		t.Fatalf("xml: got %q ok=%v", s, ok)
	}
	// nothing
	rec = []string{"1", "", "", "", "", "", "", ""}
	if _, ok := opinionPlainTextForRow(rec, cols); ok {
		t.Fatal("expected no text")
	}
}

func TestCapPlainBytes(t *testing.T) {
	t.Parallel()
	s := stringsRepeat("a", opinionBodyMaxBytes+100)
	out := capPlainBytes(s)
	if len(out) != opinionBodyMaxBytes {
		t.Fatalf("len=%d want %d", len(out), opinionBodyMaxBytes)
	}
}

func stringsRepeat(s string, n int) string {
	var b strings.Builder
	b.Grow(n * len(s))
	for i := 0; i < n; i++ {
		b.WriteString(s)
	}
	return b.String()
}
