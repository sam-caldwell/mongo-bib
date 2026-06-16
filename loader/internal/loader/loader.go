// Package loader transforms parsed legacy BibTeX entries onto the mongo-bib
// schema and upserts them into MongoDB. Every write is an idempotent upsert
// (matched on a natural key), so a full re-run converges to the same state
// without creating duplicates. Named values that recur across entries
// (journals, publishers, addresses, people) are normalized into their own
// collections and referenced by ObjectID.
package loader

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/sam-caldwell/mongo-bib/loader/internal/bibtex"
)

// Stats counts what a Load run produced. Authors/Journals/Publishers/Addresses
// count only newly created (not deduped) records, so they reflect inserts
// rather than references.
type Stats struct {
	Entries    int
	Demoted    int
	Authors    int
	Journals   int
	Publishers int
	Addresses  int
}

// Loader holds the target database and run options for a migration. A nil db is
// valid only in dry-run mode, where no collection is ever touched.
type Loader struct {
	db     *mongo.Database
	dryRun bool
	stats  Stats
}

// New returns a Loader writing to db. When dryRun is true, db may be nil:
// transforms still run (so demote/stats are exercised) but nothing is written.
func New(db *mongo.Database, dryRun bool) *Loader {
	return &Loader{db: db, dryRun: dryRun}
}

// Stats returns the running tally accumulated so far.
func (l *Loader) Stats() Stats { return l.stats }

// Load migrates every entry, stopping at the first failure. Entries are
// processed in order; the error wraps the offending entry's citekey for
// context.
func (l *Loader) Load(ctx context.Context, entries []bibtex.Entry) error {
	for _, e := range entries {
		if err := l.loadOne(ctx, e); err != nil {
			return fmt.Errorf("entry %q: %w", e.Key, err)
		}
	}
	return nil
}

// loadOne transforms a single entry onto the schema and upserts it plus its
// author links. It maps legacy/BibTeX field names onto schema keys, normalizes
// shared values (journal/publisher/address) into FK collections, applies the
// type-demotion rule, then writes (unless dry-run).
func (l *Loader) loadOne(ctx context.Context, e bibtex.Entry) error {
	f := e.Fields

	// Citekey is the entry's stable identity and upsert match key. The legacy
	// repo's UUID lives in the custom _id field; fall back to the BibTeX key
	// only when _id is absent.
	citekey := firstNonEmpty(f["_id"], e.Key)
	if citekey == "" {
		return fmt.Errorf("no citekey")
	}

	doc := bson.M{
		"citekey":    citekey,
		"entry_type": e.Type, // article | book | misc (always valid)
		"created_at": parseTime(f["created"]),
		"updated_at": parseTime(f["modified"]),
	}
	setIf(doc, "title", f["title"])
	setIf(doc, "abstract", f["abstract"])
	setIf(doc, "url", f["url"])
	setIf(doc, "doi", f["doi"])
	setIf(doc, "isbn", f["isbn"])
	setIf(doc, "pages", f["pages"])
	setIf(doc, "volume", f["volume"])
	setIf(doc, "number", f["number"])
	setIf(doc, "howpublished", f["howpublished"])
	setIf(doc, "edition", f["edition"])
	setIf(doc, "booktitle", f["booktitle"])
	setIf(doc, "note", f["note"])
	// Preserve the fine-grained semantic type (movie/website/rfc/song/video/patent).
	setIf(doc, "type", f["_type"])

	if kw := splitKeywords(f["keywords"]); len(kw) > 0 {
		doc["keywords"] = kw
	}
	if y := parseYear(f["year"], f["date"]); y > 0 {
		doc["year"] = y
	}

	if name := strings.TrimSpace(f["journal"]); name != "" {
		id, err := l.fkNamed(ctx, "journals", name)
		if err != nil {
			return err
		}
		doc["journal_id"] = id
	}
	if name := strings.TrimSpace(f["publisher"]); name != "" {
		id, err := l.fkNamed(ctx, "publishers", name)
		if err != nil {
			return err
		}
		doc["publisher_id"] = id
	}
	if text := strings.TrimSpace(f["address"]); text != "" {
		id, err := l.fkText(ctx, "addresses", text)
		if err != nil {
			return err
		}
		doc["address_id"] = id
	}

	// Demote to misc when the entry can't satisfy its type's required fields.
	demoteToMiscIfNeeded(doc, &l.stats)

	if l.dryRun {
		l.stats.Entries++
		return nil
	}

	entryID, err := l.upsertEntry(ctx, citekey, doc)
	if err != nil {
		return err
	}
	l.stats.Entries++

	// Dedupe repeated authors within one entry (the source occasionally lists
	// the same person twice); uniq_entry_person forbids the duplicate link.
	seen := map[string]bool{}
	pos := 0
	for _, p := range parseAuthors(f["author"]) {
		key := p.normalizedKey()
		if seen[key] {
			continue
		}
		seen[key] = true
		personID, err := l.upsertPerson(ctx, p)
		if err != nil {
			return err
		}
		if err := l.upsertAuthorLink(ctx, entryID, personID, pos); err != nil {
			return err
		}
		pos++
	}
	return nil
}

// upsertEntry inserts-or-replaces the entry matched on citekey and returns its
// _id. Unlike the FK helpers it uses $set (not $setOnInsert), so re-running the
// migration refreshes a changed entry's fields in place rather than skipping
// it. The follow-up FindOne covers the update (not insert) case, where
// UpsertedID is nil.
func (l *Loader) upsertEntry(ctx context.Context, citekey string, doc bson.M) (bson.ObjectID, error) {
	col := l.db.Collection("entries")
	res, err := col.UpdateOne(ctx,
		bson.M{"citekey": citekey},
		bson.M{"$set": doc},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return bson.ObjectID{}, err
	}
	if oid, ok := res.UpsertedID.(bson.ObjectID); ok {
		return oid, nil
	}
	var existing struct {
		ID bson.ObjectID `bson:"_id"`
	}
	if err := col.FindOne(ctx, bson.M{"citekey": citekey}).Decode(&existing); err != nil {
		return bson.ObjectID{}, err
	}
	return existing.ID, nil
}

// fkNamed / fkText resolve a foreign-key id, short-circuiting with a throwaway
// id under --dry-run so the demote check still sees the FK as present.
func (l *Loader) fkNamed(ctx context.Context, coll, name string) (bson.ObjectID, error) {
	if l.dryRun {
		return bson.NewObjectID(), nil
	}
	return l.upsertNamed(ctx, coll, name)
}

func (l *Loader) fkText(ctx context.Context, coll, text string) (bson.ObjectID, error) {
	if l.dryRun {
		return bson.NewObjectID(), nil
	}
	return l.upsertText(ctx, coll, text)
}

func (l *Loader) upsertNamed(ctx context.Context, coll, name string) (bson.ObjectID, error) {
	id, created, err := l.upsert(ctx, coll, bson.M{"name": name}, bson.M{"name": name, "created_at": time.Now().UTC()})
	if err == nil && created {
		switch coll {
		case "journals":
			l.stats.Journals++
		case "publishers":
			l.stats.Publishers++
		}
	}
	return id, err
}

func (l *Loader) upsertText(ctx context.Context, coll, text string) (bson.ObjectID, error) {
	id, created, err := l.upsert(ctx, coll, bson.M{"text": text}, bson.M{"text": text, "created_at": time.Now().UTC()})
	if err == nil && created {
		l.stats.Addresses++
	}
	return id, err
}

// upsertPerson dedupes people on normalizedKey (lowercased family|given) so the
// same author shared across entries resolves to one record.
func (l *Loader) upsertPerson(ctx context.Context, p person) (bson.ObjectID, error) {
	insert := bson.M{
		"family_name":    p.family,
		"normalized_key": p.normalizedKey(),
		"created_at":     time.Now().UTC(),
	}
	if p.given != "" {
		insert["given_names"] = p.given
	}
	id, created, err := l.upsert(ctx, "people", bson.M{"normalized_key": p.normalizedKey()}, insert)
	if err == nil && created {
		l.stats.Authors++
	}
	return id, err
}

// upsertAuthorLink writes the ordered entry<->person edge, keyed on
// (entry_id, position) so re-runs overwrite the same slot rather than appending
// a duplicate authorship.
func (l *Loader) upsertAuthorLink(ctx context.Context, entryID, personID bson.ObjectID, pos int) error {
	_, err := l.db.Collection("entry_authors").UpdateOne(ctx,
		bson.M{"entry_id": entryID, "position": pos},
		bson.M{"$set": bson.M{"entry_id": entryID, "person_id": personID, "position": pos}},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

// upsert inserts insertDoc only if filter matches nothing, and returns the doc's
// _id plus whether it was freshly created.
func (l *Loader) upsert(ctx context.Context, coll string, filter, insertDoc bson.M) (bson.ObjectID, bool, error) {
	col := l.db.Collection(coll)
	res, err := col.UpdateOne(ctx, filter,
		bson.M{"$setOnInsert": insertDoc},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return bson.ObjectID{}, false, err
	}
	if oid, ok := res.UpsertedID.(bson.ObjectID); ok {
		return oid, true, nil
	}
	var existing struct {
		ID bson.ObjectID `bson:"_id"`
	}
	if err := col.FindOne(ctx, filter).Decode(&existing); err != nil {
		return bson.ObjectID{}, false, err
	}
	return existing.ID, false, nil
}

// demoteToMiscIfNeeded enforces the schema's per-type required fields: an
// article needs title+year+journal, a book needs title+year+publisher. Legacy
// data that can't satisfy its declared type is reclassified as "misc" (which
// has no required fields) rather than dropped, and counted in stats.Demoted.
func demoteToMiscIfNeeded(doc bson.M, stats *Stats) {
	t, _ := doc["entry_type"].(string)
	_, hasYear := doc["year"]
	_, hasJournal := doc["journal_id"]
	_, hasPublisher := doc["publisher_id"]
	_, hasTitle := doc["title"]

	bad := false
	switch t {
	case "article":
		bad = !hasTitle || !hasYear || !hasJournal
	case "book":
		bad = !hasTitle || !hasYear || !hasPublisher
	}
	if bad {
		doc["entry_type"] = "misc"
		stats.Demoted++
	}
}

// person is a parsed author name split into family and given parts.
type person struct {
	family string
	given  string
}

// normalizedKey is the case-insensitive dedup key for a person, "family|given";
// the '|' separator avoids collisions between people whose names concatenate the
// same way (e.g. "Van|Damme" vs "Vand|amme").
func (p person) normalizedKey() string {
	return strings.ToLower(strings.TrimSpace(p.family)) + "|" + strings.ToLower(strings.TrimSpace(p.given))
}

// parseAuthors splits a BibTeX author string on " and " into individual people.
// Each name is "Family, Given" (split on the first comma); a name with no comma
// is treated as a family-only entry (e.g. a handle like "ellen_messmer").
func parseAuthors(s string) []person {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var out []person
	for _, raw := range strings.Split(s, " and ") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if i := strings.Index(raw, ","); i >= 0 {
			out = append(out, person{
				family: strings.TrimSpace(raw[:i]),
				given:  strings.TrimSpace(raw[i+1:]),
			})
		} else {
			out = append(out, person{family: raw})
		}
	}
	return out
}

// splitKeywords turns a comma-separated keyword string into a trimmed,
// order-preserving, de-duplicated slice (blanks dropped).
func splitKeywords(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, k := range strings.Split(s, ",") {
		k = strings.TrimSpace(k)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	return out
}

// parseYear prefers an explicit year field, falling back to the first 4 chars
// of an ISO-style date. Returns 0 when neither yields a number, which the
// demote check treats as "no year".
func parseYear(year, date string) int {
	if y, err := strconv.Atoi(strings.TrimSpace(year)); err == nil {
		return y
	}
	date = strings.TrimSpace(date)
	if len(date) >= 4 {
		if y, err := strconv.Atoi(date[:4]); err == nil {
			return y
		}
	}
	return 0
}

// parseTime accepts the date layouts the legacy data uses; empty or
// unrecognized input falls back to now() so created_at/updated_at are never
// zero.
func parseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Now().UTC()
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Now().UTC()
}

// setIf assigns doc[key] only when val is non-blank, keeping absent legacy
// fields out of the document instead of storing empty strings.
func setIf(doc bson.M, key, val string) {
	if v := strings.TrimSpace(val); v != "" {
		doc[key] = v
	}
}

// firstNonEmpty returns the first argument that is non-blank after trimming.
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
