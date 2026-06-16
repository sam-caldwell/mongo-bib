package bibtex

import "testing"

func TestParseSingleEntry(t *testing.T) {
	in := `@Article{key123,
  title = {Hello World},
  year = {2020},
  _id = {abc-def},
  _type = {article}
}`
	es, err := Parse(in)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(es) != 1 {
		t.Fatalf("want 1 entry, got %d", len(es))
	}
	e := es[0]
	if e.Type != "article" {
		t.Errorf("type lowercased: got %q", e.Type)
	}
	if e.Key != "key123" {
		t.Errorf("key: got %q", e.Key)
	}
	if e.Fields["title"] != "Hello World" {
		t.Errorf("title: got %q", e.Fields["title"])
	}
	if e.Fields["_id"] != "abc-def" {
		t.Errorf("_id: got %q", e.Fields["_id"])
	}
	if e.Fields["_type"] != "article" {
		t.Errorf("_type: got %q", e.Fields["_type"])
	}
}

func TestParseMultilineCollapsesWhitespace(t *testing.T) {
	in := `@misc{k,
  abstract = {line one
    line two
        line three},
}`
	es, _ := Parse(in)
	if got := es[0].Fields["abstract"]; got != "line one line two line three" {
		t.Errorf("collapse whitespace: got %q", got)
	}
}

func TestParseNestedBraces(t *testing.T) {
	in := `@misc{k, title = {A {nested} brace}, }`
	es, _ := Parse(in)
	if got := es[0].Fields["title"]; got != "A {nested} brace" {
		t.Errorf("nested braces: got %q", got)
	}
}

func TestParseQuotedAndBareValues(t *testing.T) {
	in := `@misc{k, a = "quoted val", b = 1957 }`
	es, _ := Parse(in)
	if got := es[0].Fields["a"]; got != "quoted val" {
		t.Errorf("quoted: got %q", got)
	}
	if got := es[0].Fields["b"]; got != "1957" {
		t.Errorf("bare: got %q", got)
	}
}

func TestParseMultipleEntriesAndLeadingJunk(t *testing.T) {
	in := `% a comment line
some preamble text
@article{a, title = {First} }

@book{b, title = {Second} }`
	es, err := Parse(in)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(es) != 2 {
		t.Fatalf("want 2, got %d", len(es))
	}
	if es[0].Key != "a" || es[1].Key != "b" {
		t.Errorf("keys: %q, %q", es[0].Key, es[1].Key)
	}
	if es[1].Type != "book" {
		t.Errorf("second type: %q", es[1].Type)
	}
}

func TestParseRepeatedAuthorField(t *testing.T) {
	in := `@book{k, author = {Mandelbrot, B. B. and Llosa, J. M. and Llosa, J. M.}, title = {X} }`
	es, _ := Parse(in)
	if got := es[0].Fields["author"]; got != "Mandelbrot, B. B. and Llosa, J. M. and Llosa, J. M." {
		t.Errorf("author: got %q", got)
	}
}

func TestParseEmptyInput(t *testing.T) {
	es, err := Parse("   \n\t  ")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(es) != 0 {
		t.Fatalf("want 0, got %d", len(es))
	}
}

func TestParseUnterminatedEntryErrors(t *testing.T) {
	if _, err := Parse(`@article{k, title = {X}`); err == nil {
		t.Fatal("expected error on unterminated entry")
	}
}

func TestParseMissingBraceAfterTypeErrors(t *testing.T) {
	if _, err := Parse(`@article key`); err == nil {
		t.Fatal("expected error when '{' missing after type")
	}
}

func TestParseMissingTypeErrors(t *testing.T) {
	if _, err := Parse(`@{nope}`); err == nil {
		t.Fatal("expected error when entry type missing after @")
	}
}

func TestParseUnterminatedBracedValue(t *testing.T) {
	if _, err := Parse(`@misc{k, a = {oops`); err == nil {
		t.Fatal("expected error: brace value runs to EOF")
	}
}

func TestParseUnterminatedQuotedValue(t *testing.T) {
	if _, err := Parse(`@misc{k, a = "oops`); err == nil {
		t.Fatal("expected error: quoted value runs to EOF")
	}
}

func TestParseBareValueToEOF(t *testing.T) {
	if _, err := Parse(`@misc{k, a = bare`); err == nil {
		t.Fatal("expected error: bare value runs to EOF without closing brace")
	}
}

func TestParseValueAtEOF(t *testing.T) {
	// '=' immediately followed by EOF: value() hits its eof guard.
	if _, err := Parse(`@misc{k, a =`); err == nil {
		t.Fatal("expected error: value at EOF")
	}
}

func TestParseStrayCharBetweenFields(t *testing.T) {
	// A non-identifier byte between fields is tolerated (consumed and skipped).
	es, err := Parse(`@misc{k, ! title = {X} }`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if es[0].Fields["title"] != "X" {
		t.Errorf("title after stray char: got %q", es[0].Fields["title"])
	}
}
