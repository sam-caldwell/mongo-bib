package loader

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/sam-caldwell/mongo-bib/loader/internal/bibtex"
)

func TestParseAuthors(t *testing.T) {
	cases := []struct {
		in   string
		want []person
	}{
		{"", nil},
		{"Russell, S. J. and Norvig, P.", []person{{"Russell", "S. J."}, {"Norvig", "P."}}},
		{"Lumet, Sidney", []person{{"Lumet", "Sidney"}}},
		{"ellen_messmer", []person{{"ellen_messmer", ""}}},
		{"  A, B  and  C, D ", []person{{"A", "B"}, {"C", "D"}}},
		{"X and  and Y", []person{{"X", ""}, {"Y", ""}}},
	}
	for _, c := range cases {
		got := parseAuthors(c.in)
		if len(got) != len(c.want) {
			t.Fatalf("parseAuthors(%q) len=%d want %d (%+v)", c.in, len(got), len(c.want), got)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("parseAuthors(%q)[%d]=%+v want %+v", c.in, i, got[i], c.want[i])
			}
		}
	}
}

func TestSplitKeywords(t *testing.T) {
	got := splitKeywords(" a, b ,a,, c ,b")
	want := []string{"a", "b", "c"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %v want %v", got, want)
		}
	}
	if splitKeywords("") != nil {
		t.Error("empty keywords should be nil")
	}
}

func TestParseYear(t *testing.T) {
	if parseYear("2020", "") != 2020 {
		t.Error("from year")
	}
	if parseYear("", "1957-04-10") != 1957 {
		t.Error("derive from date")
	}
	if parseYear("notanumber", "1999-01-01") != 1999 {
		t.Error("fallback to date when year unparseable")
	}
	if parseYear("", "") != 0 {
		t.Error("neither → 0")
	}
	if parseYear("", "bad") != 0 {
		t.Error("unparseable date → 0")
	}
}

func TestParseTime(t *testing.T) {
	got := parseTime("2025-10-24T01:10:31Z")
	if got.Year() != 2025 || got.Month() != time.October || got.Day() != 24 {
		t.Errorf("RFC3339 parse: %v", got)
	}
	if d := parseTime("2025-10-24"); d.Year() != 2025 {
		t.Errorf("date-only parse: %v", d)
	}
	// Empty/garbage fall back to ~now (non-zero).
	if parseTime("").IsZero() {
		t.Error("empty should fall back to now, not zero")
	}
	if parseTime("garbage").IsZero() {
		t.Error("garbage should fall back to now, not zero")
	}
}

func TestNormalizedKey(t *testing.T) {
	if k := (person{"Russell", "S. J."}).normalizedKey(); k != "russell|s. j." {
		t.Errorf("got %q", k)
	}
	if k := (person{"Handle", ""}).normalizedKey(); k != "handle|" {
		t.Errorf("got %q", k)
	}
}

func TestFirstNonEmpty(t *testing.T) {
	if firstNonEmpty("", "  ", "x", "y") != "x" {
		t.Error("first non-empty trimmed")
	}
	if firstNonEmpty("", "  ") != "" {
		t.Error("all empty → empty")
	}
}

func TestSetIf(t *testing.T) {
	d := bson.M{}
	setIf(d, "a", "  ")
	setIf(d, "b", " val ")
	if _, ok := d["a"]; ok {
		t.Error("blank should not be set")
	}
	if d["b"] != "val" {
		t.Errorf("b=%v", d["b"])
	}
}

func TestDemoteToMiscIfNeeded(t *testing.T) {
	oid := bson.NewObjectID()
	cases := []struct {
		name       string
		doc        bson.M
		wantType   string
		wantDemote int
	}{
		{"article complete", bson.M{"entry_type": "article", "title": "t", "year": 2020, "journal_id": oid}, "article", 0},
		{"article no journal", bson.M{"entry_type": "article", "title": "t", "year": 2020}, "misc", 1},
		{"article no year", bson.M{"entry_type": "article", "title": "t", "journal_id": oid}, "misc", 1},
		{"book complete", bson.M{"entry_type": "book", "title": "t", "year": 2020, "publisher_id": oid}, "book", 0},
		{"book no publisher", bson.M{"entry_type": "book", "title": "t", "year": 2020}, "misc", 1},
		{"misc untouched", bson.M{"entry_type": "misc", "title": "t"}, "misc", 0},
	}
	for _, c := range cases {
		var st Stats
		demoteToMiscIfNeeded(c.doc, &st)
		if c.doc["entry_type"] != c.wantType {
			t.Errorf("%s: entry_type=%v want %s", c.name, c.doc["entry_type"], c.wantType)
		}
		if st.Demoted != c.wantDemote {
			t.Errorf("%s: demoted=%d want %d", c.name, st.Demoted, c.wantDemote)
		}
	}
}

func TestLoadDryRun(t *testing.T) {
	entries := []bibtex.Entry{
		{Type: "article", Key: "k1", Fields: map[string]string{
			"_id": "uuid-1", "title": "Good", "year": "2020", "journal": "J", "_type": "article",
		}},
		{Type: "article", Key: "k2", Fields: map[string]string{
			"_id": "uuid-2", "title": "NoJournal", "year": "2020", // missing journal → demote
		}},
		{Type: "misc", Key: "k3", Fields: map[string]string{
			"_id": "uuid-3", "title": "M", "publisher": "P", "address": "A", // exercise fk dry-run branches
		}},
	}
	l := New(nil, true) // dry-run: nil db is never touched
	if err := l.Load(context.Background(), entries); err != nil {
		t.Fatalf("dry-run load: %v", err)
	}
	s := l.Stats()
	if s.Entries != 3 {
		t.Errorf("entries=%d want 3", s.Entries)
	}
	if s.Demoted != 1 {
		t.Errorf("demoted=%d want 1", s.Demoted)
	}
}

func TestLoadDryRunMissingCitekey(t *testing.T) {
	entries := []bibtex.Entry{{Type: "misc", Key: "", Fields: map[string]string{}}}
	if err := New(nil, true).Load(context.Background(), entries); err == nil {
		t.Fatal("expected error for entry with no citekey")
	}
}
