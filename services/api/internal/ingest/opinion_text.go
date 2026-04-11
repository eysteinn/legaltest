package ingest

import (
	"encoding/xml"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// opinionBodyMaxBytes is the maximum bytes stored in corpus_opinions.plain_text (search index source).
const opinionBodyMaxBytes = 1_000_000

// opinionTextCols holds CSV column indices for opinion body fields (optional columns may be -1).
type opinionTextCols struct {
	plainText           int
	htmlWithCitations   int
	html                int
	htmlColumbia        int
	htmlLawbox          int
	htmlAnon2020        int
	xmlHarvard          int
}

func opinionTextColsFromHeader(header []string) opinionTextCols {
	return opinionTextCols{
		plainText:         ColumnIndex(header, "plain_text"),
		htmlWithCitations: ColumnIndex(header, "html_with_citations"),
		html:              ColumnIndex(header, "html"),
		htmlColumbia:      ColumnIndex(header, "html_columbia"),
		htmlLawbox:        ColumnIndex(header, "html_lawbox"),
		htmlAnon2020:      ColumnIndex(header, "html_anon_2020"),
		xmlHarvard:        ColumnIndex(header, "xml_harvard"),
	}
}

func (c opinionTextCols) maxIndex() int {
	m := -1
	for _, v := range []int{
		c.plainText, c.htmlWithCitations, c.html, c.htmlColumbia,
		c.htmlLawbox, c.htmlAnon2020, c.xmlHarvard,
	} {
		if v > m {
			m = v
		}
	}
	return m
}

func (c opinionTextCols) cell(rec []string, col int) string {
	if col < 0 || col >= len(rec) {
		return ""
	}
	return rec[col]
}

// opinionPlainTextForRow picks searchable plain text: non-empty plain_text, else first non-empty
// HTML/XML field after stripping markup. Returns false if no usable body text.
func opinionPlainTextForRow(rec []string, c opinionTextCols) (string, bool) {
	if c.plainText < 0 {
		return "", false
	}
	raw := strings.TrimSpace(c.cell(rec, c.plainText))
	if raw != "" {
		return capPlainBytes(raw), true
	}
	for _, col := range []int{
		c.htmlWithCitations, c.html, c.htmlColumbia, c.htmlLawbox, c.htmlAnon2020,
	} {
		s := strings.TrimSpace(c.cell(rec, col))
		if s == "" {
			continue
		}
		out := strings.TrimSpace(markupToPlain(s))
		if out != "" {
			return capPlainBytes(out), true
		}
	}
	if c.xmlHarvard >= 0 {
		s := strings.TrimSpace(c.cell(rec, c.xmlHarvard))
		if s != "" {
			out := strings.TrimSpace(xmlToPlain(s))
			if out != "" {
				return capPlainBytes(out), true
			}
		}
	}
	return "", false
}

func capPlainBytes(s string) string {
	if len(s) <= opinionBodyMaxBytes {
		return s
	}
	return s[:opinionBodyMaxBytes]
}

func normalizeWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// needsTextSeparator reports whether to insert a space between two trimmed text chunks
// (e.g. block boundaries) without gluing words or splitting words from punctuation.
func needsTextSeparator(last, first rune) bool {
	if last == utf8.RuneError || first == utf8.RuneError {
		return false
	}
	if unicode.IsSpace(last) || unicode.IsSpace(first) {
		return false
	}
	if !unicode.IsGraphic(last) || !unicode.IsGraphic(first) {
		return false
	}
	// No space before common closers / punctuation.
	if strings.ContainsRune(`.,!?);:]'"»`, first) {
		return false
	}
	if strings.ContainsRune(`([«'"`, last) {
		return false
	}
	if unicode.IsLetter(last) && unicode.IsLetter(first) {
		return true
	}
	if unicode.IsNumber(last) && unicode.IsNumber(first) {
		return true
	}
	if unicode.IsLetter(last) && unicode.IsNumber(first) {
		return true
	}
	if unicode.IsNumber(last) && unicode.IsLetter(first) {
		return true
	}
	if last == ':' || last == ';' {
		return unicode.IsLetter(first) || unicode.IsNumber(first)
	}
	return false
}

// markupToPlain extracts visible text from HTML (and forgiving fragments) for FTS.
func markupToPlain(s string) string {
	doc, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return ""
	}
	var b strings.Builder
	var lastRune rune
	var hasLast bool
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		switch n.Type {
		case html.TextNode:
			chunk := strings.TrimSpace(n.Data)
			if chunk != "" {
				first, _ := utf8.DecodeRuneInString(chunk)
				if hasLast && needsTextSeparator(lastRune, first) {
					b.WriteByte(' ')
				}
				b.WriteString(chunk)
				lastRune, _ = utf8.DecodeLastRuneInString(chunk)
				hasLast = true
			}
		case html.ElementNode:
			if tag := strings.ToLower(n.Data); tag == "script" || tag == "style" {
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return normalizeWhitespace(b.String())
}

// xmlToPlain collects character data between tags (CAP / Harvard-style XML) for FTS.
func xmlToPlain(s string) string {
	dec := xml.NewDecoder(strings.NewReader(s))
	dec.Strict = false
	var b strings.Builder
	var lastRune rune
	var hasLast bool
	for {
		t, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		switch tt := t.(type) {
		case xml.CharData:
			chunk := strings.TrimSpace(string(tt))
			if chunk == "" {
				continue
			}
			first, _ := utf8.DecodeRuneInString(chunk)
			if hasLast && needsTextSeparator(lastRune, first) {
				b.WriteByte(' ')
			}
			b.WriteString(chunk)
			lastRune, _ = utf8.DecodeLastRuneInString(chunk)
			hasLast = true
		}
	}
	return normalizeWhitespace(b.String())
}
