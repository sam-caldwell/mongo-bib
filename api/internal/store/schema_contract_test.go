//go:build integration

package store

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// freshOID produces an unrelated-but-valid ObjectID. We don't need referential
// integrity here — the validator only checks bsonType:objectId, not existence.
func freshOID() bson.ObjectID { return bson.NewObjectID() }

func TestSchemaContractEntryTypes(t *testing.T) {
	db, _ := connectTestDB(t)
	ctx := context.Background()
	entries := db.Collection("entries")

	now := time.Now().UTC()

	jid := freshOID()
	pid := freshOID()
	iid := freshOID()
	sid := freshOID()

	type sample struct {
		name        string
		entryType   string
		valid       bson.M // valid doc (minus citekey/created_at, set per row)
		invalid     bson.M // doc that should fail validation
		invalidNote string
	}

	rows := []sample{
		{
			name: "article", entryType: "article",
			valid:       bson.M{"title": "T", "year": int64(2020), "journal_id": jid},
			invalid:     bson.M{"title": "T", "year": int64(2020)},
			invalidNote: "missing journal_id",
		},
		{
			name: "book", entryType: "book",
			valid:       bson.M{"title": "T", "year": int64(2020), "publisher_id": pid},
			invalid:     bson.M{"title": "T", "year": int64(2020)},
			invalidNote: "missing publisher_id",
		},
		{
			name: "booklet", entryType: "booklet",
			valid:       bson.M{"title": "T"},
			invalid:     bson.M{},
			invalidNote: "missing title",
		},
		{
			name: "inbook", entryType: "inbook",
			valid:       bson.M{"title": "T", "year": int64(2020), "publisher_id": pid},
			invalid:     bson.M{"title": "T", "publisher_id": pid},
			invalidNote: "missing year",
		},
		{
			name: "incollection", entryType: "incollection",
			valid:       bson.M{"title": "T", "year": int64(2020), "booktitle": "BT", "publisher_id": pid},
			invalid:     bson.M{"title": "T", "year": int64(2020), "publisher_id": pid},
			invalidNote: "missing booktitle",
		},
		{
			name: "inproceedings", entryType: "inproceedings",
			valid:       bson.M{"title": "T", "year": int64(2020), "booktitle": "BT"},
			invalid:     bson.M{"title": "T", "year": int64(2020)},
			invalidNote: "missing booktitle",
		},
		{
			name: "manual", entryType: "manual",
			valid:       bson.M{"title": "T"},
			invalid:     bson.M{"year": int64(2020)},
			invalidNote: "missing title",
		},
		{
			name: "mastersthesis", entryType: "mastersthesis",
			valid:       bson.M{"title": "T", "year": int64(2020), "school_id": sid},
			invalid:     bson.M{"title": "T", "year": int64(2020)},
			invalidNote: "missing school_id",
		},
		{
			name: "misc", entryType: "misc",
			valid:       bson.M{}, // misc has no extra required fields
			invalid:     bson.M{"unknown_prop": "x"},
			invalidNote: "additionalProperty",
		},
		{
			name: "phdthesis", entryType: "phdthesis",
			valid:       bson.M{"title": "T", "year": int64(2020), "school_id": sid},
			invalid:     bson.M{"title": "T", "year": int64(2020)},
			invalidNote: "missing school_id",
		},
		{
			name: "proceedings", entryType: "proceedings",
			valid:       bson.M{"title": "T", "year": int64(2020)},
			invalid:     bson.M{"title": "T"},
			invalidNote: "missing year",
		},
		{
			name: "techreport", entryType: "techreport",
			valid:       bson.M{"title": "T", "year": int64(2020), "institution_id": iid},
			invalid:     bson.M{"title": "T", "year": int64(2020)},
			invalidNote: "missing institution_id",
		},
		{
			name: "unpublished", entryType: "unpublished",
			valid:       bson.M{"title": "T", "note": "N"},
			invalid:     bson.M{"title": "T"},
			invalidNote: "missing note",
		},
	}

	for i, row := range rows {
		t.Run(row.name+"_valid", func(t *testing.T) {
			doc := bson.M{
				"citekey":    row.name + "_v",
				"entry_type": row.entryType,
				"created_at": now,
			}
			for k, v := range row.valid {
				doc[k] = v
			}
			if _, err := entries.InsertOne(ctx, doc); err != nil {
				t.Fatalf("expected valid insert for %s, got %v", row.name, err)
			}
		})
		t.Run(row.name+"_invalid", func(t *testing.T) {
			doc := bson.M{
				"citekey":    row.name + "_x",
				"entry_type": row.entryType,
				"created_at": now,
			}
			for k, v := range row.invalid {
				doc[k] = v
			}
			if _, err := entries.InsertOne(ctx, doc); err == nil {
				t.Fatalf("expected invalid insert for %s (%s) to fail, but succeeded", row.name, row.invalidNote)
			}
		})
		_ = i
	}
}

func TestSchemaContractLookupUniqueness(t *testing.T) {
	db, _ := connectTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()

	type uniqCase struct {
		name string
		col  string
		doc1 bson.M
		doc2 bson.M
	}
	cases := []uniqCase{
		{
			name: "journals.uniq_name", col: "journals",
			doc1: bson.M{"name": "J", "created_at": now},
			doc2: bson.M{"name": "J", "created_at": now},
		},
		{
			name: "publishers.uniq_name", col: "publishers",
			doc1: bson.M{"name": "P", "created_at": now},
			doc2: bson.M{"name": "P", "created_at": now},
		},
		{
			name: "series.uniq_name", col: "series",
			doc1: bson.M{"name": "S", "created_at": now},
			doc2: bson.M{"name": "S", "created_at": now},
		},
		{
			name: "institutions.uniq_name_kind", col: "institutions",
			doc1: bson.M{"name": "MIT", "kind": "school", "created_at": now},
			doc2: bson.M{"name": "MIT", "kind": "school", "created_at": now},
		},
		{
			name: "addresses.uniq_text", col: "addresses",
			doc1: bson.M{"text": "X", "created_at": now},
			doc2: bson.M{"text": "X", "created_at": now},
		},
		{
			name: "people.uniq_normalized_key", col: "people",
			doc1: bson.M{"family_name": "D", "normalized_key": "d", "created_at": now},
			doc2: bson.M{"family_name": "D", "normalized_key": "d", "created_at": now},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := db.Collection(c.col).InsertOne(ctx, c.doc1); err != nil {
				t.Fatalf("first insert: %v", err)
			}
			if _, err := db.Collection(c.col).InsertOne(ctx, c.doc2); !IsDuplicateKey(err) {
				t.Fatalf("expected duplicate key, got %v", err)
			}
		})
	}
}

func TestSchemaContractInstitutionsKind(t *testing.T) {
	db, _ := connectTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	// Each valid kind accepted, unknown kind rejected.
	for _, k := range []string{"school", "institution", "organization"} {
		if _, err := db.Collection("institutions").InsertOne(ctx, bson.M{"name": "I-" + k, "kind": k, "created_at": now}); err != nil {
			t.Fatalf("kind %s should be valid: %v", k, err)
		}
	}
	if _, err := db.Collection("institutions").InsertOne(ctx, bson.M{"name": "bad", "kind": "factory", "created_at": now}); err == nil {
		t.Fatalf("unknown kind should be rejected")
	}
}

func TestSchemaContractEntryRoleUniqueness(t *testing.T) {
	db, _ := connectTestDB(t)
	ctx := context.Background()
	eid := freshOID()
	pid := freshOID()
	other := freshOID()

	for _, col := range []string{"entry_authors", "entry_editors"} {
		t.Run(col, func(t *testing.T) {
			c := db.Collection(col)
			if _, err := c.InsertOne(ctx, bson.M{"entry_id": eid, "person_id": pid, "position": int64(0)}); err != nil {
				t.Fatalf("seed: %v", err)
			}
			// uniq_entry_position: same entry+position, different person
			if _, err := c.InsertOne(ctx, bson.M{"entry_id": eid, "person_id": other, "position": int64(0)}); !IsDuplicateKey(err) {
				t.Fatalf("expected uniq_entry_position dup, got %v", err)
			}
			// uniq_entry_person: same entry+person, different position
			if _, err := c.InsertOne(ctx, bson.M{"entry_id": eid, "person_id": pid, "position": int64(1)}); !IsDuplicateKey(err) {
				t.Fatalf("expected uniq_entry_person dup, got %v", err)
			}
			// Different entry+position+person OK
			if _, err := c.InsertOne(ctx, bson.M{"entry_id": freshOID(), "person_id": pid, "position": int64(0)}); err != nil {
				t.Fatalf("unrelated insert should succeed: %v", err)
			}
		})
	}
}

func TestSchemaContractEntriesAdditionalPropertiesRejected(t *testing.T) {
	db, _ := connectTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	if _, err := db.Collection("entries").InsertOne(ctx, bson.M{
		"citekey": "addprop", "entry_type": "misc", "created_at": now,
		"unknown_field": "boom",
	}); err == nil {
		t.Fatalf("additional property should be rejected")
	}
}

func TestSchemaContractYearBounds(t *testing.T) {
	db, _ := connectTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()

	// year too small
	if _, err := db.Collection("entries").InsertOne(ctx, bson.M{
		"citekey": "y_low", "entry_type": "misc", "created_at": now, "year": int64(-9000),
	}); err == nil {
		t.Fatalf("year < -3000 should be rejected")
	}
	// year too big
	if _, err := db.Collection("entries").InsertOne(ctx, bson.M{
		"citekey": "y_hi", "entry_type": "misc", "created_at": now, "year": int64(99999),
	}); err == nil {
		t.Fatalf("year > 9999 should be rejected")
	}
	// year as int (int32) also accepted
	if _, err := db.Collection("entries").InsertOne(ctx, bson.M{
		"citekey": "y_ok_int", "entry_type": "misc", "created_at": now, "year": int32(1984),
	}); err != nil {
		t.Fatalf("int year should be accepted: %v", err)
	}
}
