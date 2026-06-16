// Package bibtex provides a tolerant parser for the legacy bibliography's
// data/library.bib. It handles brace-delimited values that span multiple lines
// and arbitrary field names (the file carries custom fields like _id, _type,
// verified_by). Whitespace runs inside a value are collapsed to single spaces,
// matching BibTeX's treatment of line breaks as whitespace.
package bibtex

import (
	"fmt"
	"strings"
	"unicode"
)

// Entry is one parsed @-record. Field names are lowercased; custom legacy
// fields (_id, _type, verified_by, ...) are preserved verbatim alongside the
// standard BibTeX ones.
type Entry struct {
	Type   string // entry type, lowercased (article, book, misc)
	Key    string // citation key
	Fields map[string]string
}

// parser is a single-pass rune scanner over the .bib input. i is the cursor
// into s; n is len(s) cached so eof() stays a cheap comparison.
type parser struct {
	s []rune
	i int
	n int
}

// Parse scans every @-record in input and returns the entries in file order.
// Leading junk before the first '@' (comments, preamble) is skipped. It is
// tolerant of the legacy file's quirks but still rejects structurally broken
// entries (missing '{', unterminated value/entry) with an error.
func Parse(input string) ([]Entry, error) {
	p := &parser{s: []rune(input)}
	p.n = len(p.s)
	var out []Entry
	for {
		p.skipUntilAt()
		if p.eof() {
			return out, nil
		}
		e, err := p.entry()
		if err != nil {
			return out, err
		}
		if e != nil {
			out = append(out, *e)
		}
	}
}

func (p *parser) eof() bool { return p.i >= p.n }

func (p *parser) skipUntilAt() {
	for !p.eof() && p.s[p.i] != '@' {
		p.i++
	}
}

// entry parses one "@type{key, field = value, ...}" record. The cursor must be
// on the '@'. Stray non-identifier bytes between fields are tolerated (skipped),
// but a missing '{' or a value/entry that runs to EOF is an error.
func (p *parser) entry() (*Entry, error) {
	if p.eof() || p.s[p.i] != '@' {
		return nil, nil
	}
	p.i++ // consume '@'
	typ := p.ident()
	if typ == "" {
		return nil, fmt.Errorf("expected entry type at offset %d", p.i)
	}
	p.skipSpace()
	if p.eof() || p.s[p.i] != '{' {
		return nil, fmt.Errorf("expected '{' after @%s", typ)
	}
	p.i++ // consume '{'

	// The citation key runs from '{' to the first ',' (or '}' for a keyless,
	// fieldless entry). Consume the trailing ',' so the field loop starts clean.
	key := strings.TrimSpace(p.readUntil(',', '}'))
	if !p.eof() && p.s[p.i] == ',' {
		p.i++
	}

	e := &Entry{Type: strings.ToLower(typ), Key: key, Fields: map[string]string{}}
	for {
		p.skipSpace()
		if p.eof() {
			return nil, fmt.Errorf("unterminated entry @%s{%s", typ, key)
		}
		if p.s[p.i] == '}' {
			p.i++
			return e, nil
		}
		name := p.ident()
		if name == "" {
			// Tolerate stray characters/commas between fields.
			p.i++
			continue
		}
		p.skipSpace()
		if !p.eof() && p.s[p.i] == '=' {
			p.i++
		}
		p.skipSpace()
		val := p.value()
		e.Fields[strings.ToLower(name)] = collapseSpace(val)
		p.skipSpace()
		if !p.eof() && p.s[p.i] == ',' {
			p.i++
		}
	}
}

// ident reads a run of identifier characters. The set is deliberately wide
// (allows _ - . :) so legacy custom field names like _id and _type parse as
// single tokens.
func (p *parser) ident() string {
	start := p.i
	for !p.eof() {
		c := p.s[p.i]
		if unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_' || c == '-' || c == '.' || c == ':' {
			p.i++
		} else {
			break
		}
	}
	return string(p.s[start:p.i])
}

// value reads a field value in one of BibTeX's three forms: brace-delimited,
// quote-delimited, or bare (a number or unquoted token terminated by ',' or
// '}'). The leading delimiter selects the form.
func (p *parser) value() string {
	if p.eof() {
		return ""
	}
	switch p.s[p.i] {
	case '{':
		return p.braced()
	case '"':
		return p.quoted()
	default:
		return strings.TrimSpace(p.readUntil(',', '}'))
	}
}

// braced reads a {...} value, tracking brace depth so nested braces (e.g.
// "A {nested} brace", or BibTeX's case-protection groups) are kept literally
// and only the matching outer '}' ends the value. Running to EOF leaves the
// cursor at EOF, which the entry loop reports as an unterminated entry.
func (p *parser) braced() string {
	p.i++ // consume '{'
	depth := 1
	start := p.i
	for !p.eof() {
		switch p.s[p.i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				v := string(p.s[start:p.i])
				p.i++ // consume closing '}'
				return v
			}
		}
		p.i++
	}
	return string(p.s[start:p.i])
}

// quoted reads a "..."-delimited value. Braces are not tracked here; the first
// unescaped '"' ends the value (the legacy file has no embedded quotes to worry
// about).
func (p *parser) quoted() string {
	p.i++ // consume '"'
	start := p.i
	for !p.eof() && p.s[p.i] != '"' {
		p.i++
	}
	v := string(p.s[start:p.i])
	if !p.eof() {
		p.i++ // consume closing '"'
	}
	return v
}

func (p *parser) readUntil(stops ...rune) string {
	start := p.i
	for !p.eof() {
		for _, st := range stops {
			if p.s[p.i] == st {
				return string(p.s[start:p.i])
			}
		}
		p.i++
	}
	return string(p.s[start:p.i])
}

func (p *parser) skipSpace() {
	for !p.eof() && unicode.IsSpace(p.s[p.i]) {
		p.i++
	}
}

// collapseSpace reduces any run of whitespace (including the newlines/indent of
// a multi-line braced value) to a single space, matching BibTeX's treatment of
// line breaks as ordinary whitespace.
func collapseSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
