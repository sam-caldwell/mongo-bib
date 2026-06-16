//go:build integration

package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const missingHex = "111111111111111111111111"

func TestIntegrationJournalsCRUD(t *testing.T) {
	_, s := connectTestDB(t)
	ctx := context.Background()

	id, doc, err := s.CreateJournal(ctx, map[string]any{"name": "Journal A"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if id == "" || doc["name"] != "Journal A" {
		t.Fatalf("bad create result: %s %v", id, doc)
	}

	if _, _, err := s.CreateJournal(ctx, map[string]any{"name": "Journal A"}); !IsDuplicateKey(err) {
		t.Fatalf("expected duplicate-key, got %v", err)
	}

	got, err := s.GetJournal(ctx, id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got["name"] != "Journal A" {
		t.Fatalf("get mismatch: %v", got)
	}

	if _, err := s.GetJournal(ctx, "not-hex"); err == nil {
		t.Fatalf("expected invalid hex error")
	}
	if _, err := s.GetJournal(ctx, missingHex); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	docs, total, err := s.ListJournals(ctx, 1, 10)
	if err != nil || total != 1 || len(docs) != 1 {
		t.Fatalf("list: total=%d len=%d err=%v", total, len(docs), err)
	}

	n, err := s.CountJournals(ctx, map[string]any{"name": "Journal A"})
	if err != nil || n != 1 {
		t.Fatalf("count: %d %v", n, err)
	}

	if _, err := s.UpdateJournal(ctx, id, map[string]any{"name": "Journal B", "ignored": "x"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := s.UpdateJournal(ctx, "not-hex", map[string]any{"name": "x"}); err == nil {
		t.Fatalf("expected invalid hex")
	}
	if _, err := s.UpdateJournal(ctx, missingHex, map[string]any{"name": "ZZZ"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update missing: %v", err)
	}
	if _, err := s.UpdateJournal(ctx, id, nil); err == nil {
		t.Fatalf("nil data should error")
	}

	if err := s.DeleteJournal(ctx, id); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := s.DeleteJournal(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
	if err := s.DeleteJournal(ctx, "bad"); err == nil {
		t.Fatalf("invalid delete hex")
	}
}

func TestIntegrationLookupTables(t *testing.T) {
	_, s := connectTestDB(t)
	ctx := context.Background()

	// publishers
	id, _, err := s.CreatePublisher(ctx, map[string]any{"name": "Pub1"})
	if err != nil {
		t.Fatalf("publisher create: %v", err)
	}
	if _, err := s.UpdatePublisher(ctx, id, map[string]any{"name": "Pub1b"}); err != nil {
		t.Fatalf("publisher update: %v", err)
	}
	if _, err := s.GetPublisher(ctx, id); err != nil {
		t.Fatalf("publisher get: %v", err)
	}
	docs, total, err := s.ListPublishers(ctx, 1, 5)
	if err != nil || total != 1 || len(docs) != 1 {
		t.Fatalf("publisher list: %v %d %d", err, total, len(docs))
	}
	if n, err := s.CountPublishers(ctx, nil); err != nil || n != 1 {
		t.Fatalf("publisher count: %v %d", err, n)
	}
	if err := s.DeletePublisher(ctx, id); err != nil {
		t.Fatalf("publisher delete: %v", err)
	}

	// series
	sid, _, err := s.CreateSeries(ctx, map[string]any{"name": "Ser1"})
	if err != nil {
		t.Fatalf("series create: %v", err)
	}
	if _, err := s.UpdateSeries(ctx, sid, map[string]any{"name": "Ser1b"}); err != nil {
		t.Fatalf("series update: %v", err)
	}
	if _, err := s.GetSeries(ctx, sid); err != nil {
		t.Fatalf("series get: %v", err)
	}
	if _, _, err := s.ListSeries(ctx, 1, 5); err != nil {
		t.Fatalf("series list: %v", err)
	}
	if _, err := s.CountSeries(ctx, nil); err != nil {
		t.Fatalf("series count: %v", err)
	}
	if err := s.DeleteSeries(ctx, sid); err != nil {
		t.Fatalf("series delete: %v", err)
	}

	// institutions
	iid, _, err := s.CreateInstitution(ctx, map[string]any{"name": "MIT", "kind": "school"})
	if err != nil {
		t.Fatalf("institution create: %v", err)
	}
	if _, err := s.UpdateInstitution(ctx, iid, map[string]any{"name": "MIT2"}); err != nil {
		t.Fatalf("institution update: %v", err)
	}
	if _, err := s.GetInstitution(ctx, iid); err != nil {
		t.Fatalf("institution get: %v", err)
	}
	if _, _, err := s.ListInstitutions(ctx, 1, 5); err != nil {
		t.Fatalf("institution list: %v", err)
	}
	if _, err := s.CountInstitutions(ctx, nil); err != nil {
		t.Fatalf("institution count: %v", err)
	}
	if err := s.DeleteInstitution(ctx, iid); err != nil {
		t.Fatalf("institution delete: %v", err)
	}

	// addresses
	aid, _, err := s.CreateAddress(ctx, map[string]any{"text": "1 Main St"})
	if err != nil {
		t.Fatalf("address create: %v", err)
	}
	if _, err := s.UpdateAddress(ctx, aid, map[string]any{"text": "2 Main St"}); err != nil {
		t.Fatalf("address update: %v", err)
	}
	if _, err := s.GetAddress(ctx, aid); err != nil {
		t.Fatalf("address get: %v", err)
	}
	if _, _, err := s.ListAddresses(ctx, 1, 5); err != nil {
		t.Fatalf("address list: %v", err)
	}
	if _, err := s.CountAddresses(ctx, nil); err != nil {
		t.Fatalf("address count: %v", err)
	}
	if err := s.DeleteAddress(ctx, aid); err != nil {
		t.Fatalf("address delete: %v", err)
	}

	// people
	pid, _, err := s.CreatePerson(ctx, map[string]any{"family_name": "Doe", "given_names": "Jane", "normalized_key": "doe_j"})
	if err != nil {
		t.Fatalf("person create: %v", err)
	}
	if _, _, err := s.CreatePerson(ctx, map[string]any{"family_name": "Doe", "normalized_key": "doe_j"}); !IsDuplicateKey(err) {
		t.Fatalf("expected duplicate person, got %v", err)
	}
	if _, err := s.UpdatePerson(ctx, pid, map[string]any{"given_names": "Janet", "_id": "ignored", "created_at": "ignored"}); err != nil {
		t.Fatalf("person update: %v", err)
	}
	if _, err := s.GetPerson(ctx, pid); err != nil {
		t.Fatalf("person get: %v", err)
	}
	if _, _, err := s.ListPeople(ctx, 1, 5); err != nil {
		t.Fatalf("person list: %v", err)
	}
	if _, err := s.CountPeople(ctx, nil); err != nil {
		t.Fatalf("person count: %v", err)
	}
	if err := s.DeletePerson(ctx, pid); err != nil {
		t.Fatalf("person delete: %v", err)
	}
}

func TestIntegrationCreateLookupSadPaths(t *testing.T) {
	_, s := connectTestDB(t)
	ctx := context.Background()
	if _, _, err := s.CreateJournal(ctx, nil); err == nil {
		t.Fatalf("nil data should error")
	}
	if _, err := s.UpdateJournal(ctx, "x", nil); err == nil {
		t.Fatalf("nil update should error")
	}
	// Empty payload after filtering -> no updatable fields.
	id, _, err := s.CreateJournal(ctx, map[string]any{"name": "J"})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := s.UpdateJournal(ctx, id, map[string]any{"only_unknown": 1}); err == nil {
		t.Fatalf("expected error for empty payload")
	}
}

func TestIntegrationEntriesCRUD(t *testing.T) {
	_, s := connectTestDB(t)
	ctx := context.Background()

	// Need a journal_id for type=article.
	jid, _, err := s.CreateJournal(ctx, map[string]any{"name": "J of Z"})
	if err != nil {
		t.Fatalf("seed journal: %v", err)
	}

	// Sad: bad ObjectID hex in journal_id.
	if _, _, err := s.CreateEntry(ctx, map[string]any{
		"citekey": "x1", "entry_type": "article", "title": "T", "year": int64(2020),
		"journal_id": "not-hex",
	}); err == nil {
		t.Fatalf("expected bad hex error")
	}

	// Sad: validator failure (article missing journal_id).
	if _, _, err := s.CreateEntry(ctx, map[string]any{
		"citekey": "x2", "entry_type": "article", "title": "T", "year": int64(2020),
	}); err == nil {
		t.Fatalf("expected validator failure for article without journal_id")
	}

	// Happy
	id, doc, err := s.CreateEntry(ctx, map[string]any{
		"citekey": "good1", "entry_type": "article", "title": "T", "year": int64(2020),
		"journal_id": jid,
	})
	if err != nil {
		t.Fatalf("create entry: %v", err)
	}
	if doc["citekey"] != "good1" {
		t.Fatalf("bad echo: %v", doc)
	}

	// Duplicate citekey
	if _, _, err := s.CreateEntry(ctx, map[string]any{
		"citekey": "good1", "entry_type": "article", "title": "T2", "year": int64(2021),
		"journal_id": jid,
	}); !IsDuplicateKey(err) {
		t.Fatalf("expected duplicate citekey: %v", err)
	}

	if _, err := s.GetEntry(ctx, id); err != nil {
		t.Fatalf("get entry: %v", err)
	}
	if _, err := s.GetEntry(ctx, "bad"); err == nil {
		t.Fatalf("bad hex must error")
	}
	if _, err := s.GetEntry(ctx, missingHex); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing entry: %v", err)
	}

	if _, _, err := s.ListEntries(ctx, 1, 10); err != nil {
		t.Fatalf("list: %v", err)
	}
	if _, err := s.CountEntries(ctx, nil); err != nil {
		t.Fatalf("count: %v", err)
	}

	if _, err := s.UpdateEntry(ctx, id, map[string]any{"title": "T-upd"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := s.UpdateEntry(ctx, id, nil); err == nil {
		t.Fatalf("nil update")
	}
	if _, err := s.UpdateEntry(ctx, "bad", map[string]any{"title": "T"}); err == nil {
		t.Fatalf("bad hex update")
	}
	if _, err := s.UpdateEntry(ctx, missingHex, map[string]any{"title": "T"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update missing: %v", err)
	}
	// Update with bad ObjectID field value
	if _, err := s.UpdateEntry(ctx, id, map[string]any{"journal_id": "not-hex"}); err == nil {
		t.Fatalf("bad field hex on update")
	}

	if err := s.DeleteEntry(ctx, id); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := s.DeleteEntry(ctx, "bad"); err == nil {
		t.Fatalf("bad delete hex")
	}
	if err := s.DeleteEntry(ctx, missingHex); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete missing: %v", err)
	}
}

func TestIntegrationEntriesCreateWithExplicitCreatedAt(t *testing.T) {
	_, s := connectTestDB(t)
	ctx := context.Background()
	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	_, doc, err := s.CreateEntry(ctx, map[string]any{
		"citekey": "ck", "entry_type": "misc",
		"created_at": now,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	got, ok := doc["created_at"].(time.Time)
	if !ok || !got.Equal(now) {
		t.Fatalf("created_at not preserved: %v", doc["created_at"])
	}
}

func TestIntegrationEntryRoles(t *testing.T) {
	db, s := connectTestDB(t)
	ctx := context.Background()

	// seed an entry + person
	_, _, _ = s.CreateJournal(ctx, map[string]any{"name": "JJ"})
	jid, _, _ := s.CreateJournal(ctx, map[string]any{"name": "JJ2"})
	eid, _, err := s.CreateEntry(ctx, map[string]any{
		"citekey": "ck1", "entry_type": "article", "title": "T", "year": int64(2020), "journal_id": jid,
	})
	if err != nil {
		t.Fatalf("seed entry: %v", err)
	}
	pid, _, err := s.CreatePerson(ctx, map[string]any{"family_name": "X", "normalized_key": "x"})
	if err != nil {
		t.Fatalf("seed person: %v", err)
	}

	// Sad: bad entry_id hex
	if _, _, err := s.CreateEntryAuthor(ctx, map[string]any{"entry_id": "bad", "person_id": pid, "position": int64(0)}); err == nil {
		t.Fatalf("bad entry_id hex")
	}
	// Sad: nil
	if _, _, err := s.CreateEntryAuthor(ctx, nil); err == nil {
		t.Fatalf("nil data")
	}

	// Happy
	id, _, err := s.CreateEntryAuthor(ctx, map[string]any{"entry_id": eid, "person_id": pid, "position": int64(0)})
	if err != nil {
		t.Fatalf("create entry_author: %v", err)
	}
	// Duplicate (entry_id, position)
	if _, _, err := s.CreateEntryAuthor(ctx, map[string]any{"entry_id": eid, "person_id": pid, "position": int64(0)}); !IsDuplicateKey(err) {
		t.Fatalf("expected duplicate position: %v", err)
	}

	if _, _, err := s.ListEntryAuthors(ctx, 1, 10); err != nil {
		t.Fatalf("list: %v", err)
	}
	if _, err := s.GetEntryAuthor(ctx, id); err != nil {
		t.Fatalf("get: %v", err)
	}
	if _, err := s.CountEntryAuthors(ctx, nil); err != nil {
		t.Fatalf("count: %v", err)
	}
	if _, err := s.UpdateEntryAuthor(ctx, id, map[string]any{"position": int64(1)}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := s.UpdateEntryAuthor(ctx, id, nil); err == nil {
		t.Fatalf("nil update")
	}
	if _, err := s.UpdateEntryAuthor(ctx, id, map[string]any{"entry_id": "not-hex"}); err == nil {
		t.Fatalf("bad hex update")
	}
	if err := s.DeleteEntryAuthor(ctx, id); err != nil {
		t.Fatalf("delete: %v", err)
	}

	// entry_editors symmetric
	eeid, _, err := s.CreateEntryEditor(ctx, map[string]any{"entry_id": eid, "person_id": pid, "position": int64(0)})
	if err != nil {
		t.Fatalf("editor create: %v", err)
	}
	if _, err := s.GetEntryEditor(ctx, eeid); err != nil {
		t.Fatalf("editor get: %v", err)
	}
	if _, _, err := s.ListEntryEditors(ctx, 1, 10); err != nil {
		t.Fatalf("editor list: %v", err)
	}
	if _, err := s.CountEntryEditors(ctx, nil); err != nil {
		t.Fatalf("editor count: %v", err)
	}
	if _, err := s.UpdateEntryEditor(ctx, eeid, map[string]any{"position": int64(2)}); err != nil {
		t.Fatalf("editor update: %v", err)
	}
	if _, err := s.UpdateEntryEditor(ctx, eeid, nil); err == nil {
		t.Fatalf("editor nil update")
	}
	if err := s.DeleteEntryEditor(ctx, eeid); err != nil {
		t.Fatalf("editor delete: %v", err)
	}

	// sanity: indexes were created
	cur, err := db.Collection("entry_authors").Indexes().List(ctx)
	if err != nil {
		t.Fatalf("indexes list: %v", err)
	}
	defer cur.Close(ctx)
	names := map[string]bool{}
	for cur.Next(ctx) {
		var d bson.M
		if err := cur.Decode(&d); err == nil {
			if n, ok := d["name"].(string); ok {
				names[n] = true
			}
		}
	}
	for _, want := range []string{"uniq_entry_position", "uniq_entry_person", "by_person"} {
		if !names[want] {
			t.Fatalf("missing index %q in %v", want, names)
		}
	}
}

// Cover the listCollection cursor decode error path indirectly: insert a doc
// where required field is wrong type, then bypass schema by toggling validation
// off temporarily would be invasive. Instead verify that an empty collection
// returns an empty slice with no error.
func TestIntegrationSearchEntries(t *testing.T) {
	_, s := connectTestDB(t)
	ctx := context.Background()

	jid, _, err := s.CreateJournal(ctx, map[string]any{"name": "Nature"})
	if err != nil {
		t.Fatalf("seed journal: %v", err)
	}
	pid, _, err := s.CreatePerson(ctx, map[string]any{"family_name": "Mandelbrot", "given_names": "B. B.", "normalized_key": "mandelbrot|b. b."})
	if err != nil {
		t.Fatalf("seed person: %v", err)
	}

	// A: title + publication(journal) match
	if _, _, err := s.CreateEntry(ctx, map[string]any{"citekey": "A", "entry_type": "article", "title": "Fractals", "year": 2020, "journal_id": jid}); err != nil {
		t.Fatalf("seed A: %v", err)
	}
	// B: keyword match
	if _, _, err := s.CreateEntry(ctx, map[string]any{"citekey": "B", "entry_type": "misc", "title": "Other", "keywords": []string{"chaos", "geometry"}}); err != nil {
		t.Fatalf("seed B: %v", err)
	}
	// C: author match (via junction)
	cid, _, err := s.CreateEntry(ctx, map[string]any{"citekey": "C", "entry_type": "misc", "title": "Authored"})
	if err != nil {
		t.Fatalf("seed C: %v", err)
	}
	if _, _, err := s.CreateEntryAuthor(ctx, map[string]any{"entry_id": cid, "person_id": pid, "position": 0}); err != nil {
		t.Fatalf("seed author link: %v", err)
	}
	// D: matches none of the search terms below
	if _, _, err := s.CreateEntry(ctx, map[string]any{"citekey": "D", "entry_type": "misc", "title": "Unrelated", "keywords": []string{"xyz"}}); err != nil {
		t.Fatalf("seed D: %v", err)
	}

	cases := []struct {
		term      string
		wantCount int
		wantKeys  []string
	}{
		{"Fractals", 1, []string{"A"}},   // title
		{"nature", 1, []string{"A"}},     // publication (journal), case-insensitive
		{"chaos", 1, []string{"B"}},      // keyword
		{"Mandelbrot", 1, []string{"C"}}, // author via junction
		{"zzz-no-match", 0, nil},
		{"(", 0, nil}, // regex metachar must be escaped, not error
	}
	for _, c := range cases {
		docs, total, err := s.SearchEntries(ctx, c.term, 1, 50)
		if err != nil {
			t.Fatalf("search %q: %v", c.term, err)
		}
		if int(total) != c.wantCount || len(docs) != c.wantCount {
			t.Errorf("search %q: total=%d len=%d want %d", c.term, total, len(docs), c.wantCount)
			continue
		}
		got := map[string]bool{}
		for _, d := range docs {
			got[d["citekey"].(string)] = true
		}
		for _, k := range c.wantKeys {
			if !got[k] {
				t.Errorf("search %q: missing %s in %v", c.term, k, got)
			}
		}
	}
}

func TestIntegrationListEmpty(t *testing.T) {
	_, s := connectTestDB(t)
	docs, total, err := s.ListEntries(context.Background(), 1, 10)
	if err != nil || total != 0 || len(docs) != 0 {
		t.Fatalf("empty list: err=%v total=%d len=%d", err, total, len(docs))
	}
}

// validate that filtering allowed keeps lookups within validator bounds.
func TestIntegrationFilterAllowedStripsUnknown(t *testing.T) {
	_, s := connectTestDB(t)
	ctx := context.Background()
	_, doc, err := s.CreateJournal(ctx, map[string]any{"name": "JX", "rogue": "field"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, has := doc["rogue"]; has {
		t.Fatalf("rogue field leaked through filter: %v", doc)
	}
}

// Make sure the error string from insertOne propagates an identifiable message
// (used by handler mapping). We don't require exact text — just non-empty.
func TestIntegrationValidatorErrorMessageNonEmpty(t *testing.T) {
	_, s := connectTestDB(t)
	_, _, err := s.CreateEntry(context.Background(), map[string]any{
		"citekey": "bad", "entry_type": "article",
	})
	if err == nil {
		t.Fatalf("expected validator error")
	}
	if strings.TrimSpace(err.Error()) == "" {
		t.Fatalf("empty error string")
	}
}
