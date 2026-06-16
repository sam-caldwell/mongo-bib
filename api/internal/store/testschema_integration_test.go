//go:build integration

package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Test-side mirror of db/schema/setup.js. We re-author the validators here in
// pure BSON rather than execing mongosh because (a) mongosh is not guaranteed
// to be on the host PATH (it lives in the mongo-bib-mongo container), and
// (b) keeping the contract in Go lets the schema-contract tests run against
// any reachable mongo without external tooling. The structure is identical to
// setup.js; the schema-contract suite is the canary if these drift apart.

func testMongoURI() string {
	if v := os.Getenv("TEST_MONGODB_URI"); v != "" {
		return v
	}
	return "mongodb://localhost:27017/?directConnection=true"
}

func randDBName(t *testing.T) string {
	t.Helper()
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatalf("rand: %v", err)
	}
	return "bibliography_test_" + hex.EncodeToString(b[:])
}

// connectTestDB connects, applies the schema, and registers a cleanup that
// drops the database + disconnects the client.
func connectTestDB(t *testing.T) (*mongo.Database, *Store) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := mongo.Connect(options.Client().ApplyURI(testMongoURI()))
	if err != nil {
		t.Skipf("mongo not reachable: %v", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		t.Skipf("mongo ping failed: %v", err)
	}
	name := randDBName(t)
	db := client.Database(name)
	if err := applyTestSchema(ctx, db); err != nil {
		_ = db.Drop(ctx)
		_ = client.Disconnect(ctx)
		t.Fatalf("apply schema: %v", err)
	}
	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer dropCancel()
		_ = db.Drop(dropCtx)
		_ = client.Disconnect(dropCtx)
	})
	return db, New(db)
}

func applyTestSchema(ctx context.Context, db *mongo.Database) error {
	specs := []struct {
		name      string
		validator bson.M
	}{
		{"entries", entriesValidator()},
		{"people", peopleValidator()},
		{"entry_authors", entryRoleValidator()},
		{"entry_editors", entryRoleValidator()},
		{"journals", namedTableValidator(nil, nil)},
		{"publishers", namedTableValidator(nil, nil)},
		{"series", namedTableValidator(nil, nil)},
		{"institutions", namedTableValidator(bson.M{"kind": bson.M{"enum": bson.A{"school", "institution", "organization"}}}, []string{"kind"})},
		{"addresses", addressesValidator()},
	}
	for _, sp := range specs {
		opts := options.CreateCollection().
			SetValidator(bson.M{"$jsonSchema": sp.validator}).
			SetValidationLevel("strict").
			SetValidationAction("error")
		if err := db.CreateCollection(ctx, sp.name, opts); err != nil {
			return err
		}
	}
	if err := createTestIndexes(ctx, db); err != nil {
		return err
	}
	return nil
}

func createTestIndexes(ctx context.Context, db *mongo.Database) error {
	mk := func(name string, keys bson.D, unique bool) mongo.IndexModel {
		opt := options.Index().SetName(name)
		if unique {
			opt = opt.SetUnique(true)
		}
		return mongo.IndexModel{Keys: keys, Options: opt}
	}
	if _, err := db.Collection("entries").Indexes().CreateMany(ctx, []mongo.IndexModel{
		mk("uniq_citekey", bson.D{{Key: "citekey", Value: 1}}, true),
		mk("by_entry_type", bson.D{{Key: "entry_type", Value: 1}}, false),
		mk("by_year", bson.D{{Key: "year", Value: 1}}, false),
		mk("by_journal", bson.D{{Key: "journal_id", Value: 1}}, false),
		mk("by_publisher", bson.D{{Key: "publisher_id", Value: 1}}, false),
	}); err != nil {
		return err
	}
	if _, err := db.Collection("people").Indexes().CreateMany(ctx, []mongo.IndexModel{
		mk("uniq_normalized_key", bson.D{{Key: "normalized_key", Value: 1}}, true),
	}); err != nil {
		return err
	}
	for _, c := range []string{"entry_authors", "entry_editors"} {
		if _, err := db.Collection(c).Indexes().CreateMany(ctx, []mongo.IndexModel{
			mk("uniq_entry_position", bson.D{{Key: "entry_id", Value: 1}, {Key: "position", Value: 1}}, true),
			mk("uniq_entry_person", bson.D{{Key: "entry_id", Value: 1}, {Key: "person_id", Value: 1}}, true),
			mk("by_person", bson.D{{Key: "person_id", Value: 1}}, false),
		}); err != nil {
			return err
		}
	}
	for _, c := range []string{"journals", "publishers", "series"} {
		if _, err := db.Collection(c).Indexes().CreateMany(ctx, []mongo.IndexModel{
			mk("uniq_name", bson.D{{Key: "name", Value: 1}}, true),
		}); err != nil {
			return err
		}
	}
	if _, err := db.Collection("institutions").Indexes().CreateMany(ctx, []mongo.IndexModel{
		mk("uniq_name_kind", bson.D{{Key: "name", Value: 1}, {Key: "kind", Value: 1}}, true),
	}); err != nil {
		return err
	}
	if _, err := db.Collection("addresses").Indexes().CreateMany(ctx, []mongo.IndexModel{
		mk("uniq_text", bson.D{{Key: "text", Value: 1}}, true),
	}); err != nil {
		return err
	}
	return nil
}

// --- validator definitions, mirroring setup.js ----------------------------

func intOrLong() bson.A { return bson.A{"int", "long"} }

func entriesValidator() bson.M {
	str := bson.M{"bsonType": "string"}
	oid := bson.M{"bsonType": "objectId"}
	dt := bson.M{"bsonType": "date"}
	yr := bson.M{"bsonType": intOrLong(), "minimum": -3000, "maximum": 9999}
	entryTypes := bson.A{
		"article", "book", "booklet", "inbook", "incollection",
		"inproceedings", "manual", "mastersthesis", "misc",
		"phdthesis", "proceedings", "techreport", "unpublished",
	}
	properties := bson.M{
		"_id":             oid,
		"citekey":         bson.M{"bsonType": "string", "minLength": 1},
		"entry_type":      bson.M{"enum": entryTypes},
		"title":           str,
		"booktitle":       str,
		"year":            yr,
		"month":           str,
		"chapter":         str,
		"pages":           str,
		"volume":          str,
		"number":          str,
		"edition":         str,
		"type":            str,
		"note":            str,
		"annote":          str,
		"howpublished":    str,
		"key":             str,
		"crossref_id":     oid,
		"journal_id":      oid,
		"publisher_id":    oid,
		"series_id":       oid,
		"school_id":       oid,
		"institution_id":  oid,
		"organization_id": oid,
		"address_id":      oid,
		"doi":             str,
		"isbn":            str,
		"url":             str,
		"accessed":        dt,
		"keywords":        bson.M{"bsonType": "array", "items": bson.M{"bsonType": "string"}},
		"created_at":      dt,
		"updated_at":      dt,
	}
	oneOf := bson.A{
		bson.M{"properties": bson.M{"entry_type": bson.M{"enum": bson.A{"article"}}}, "required": bson.A{"title", "year", "journal_id"}},
		bson.M{"properties": bson.M{"entry_type": bson.M{"enum": bson.A{"book"}}}, "required": bson.A{"title", "year", "publisher_id"}},
		bson.M{"properties": bson.M{"entry_type": bson.M{"enum": bson.A{"booklet"}}}, "required": bson.A{"title"}},
		bson.M{"properties": bson.M{"entry_type": bson.M{"enum": bson.A{"inbook"}}}, "required": bson.A{"title", "year", "publisher_id"}},
		bson.M{"properties": bson.M{"entry_type": bson.M{"enum": bson.A{"incollection"}}}, "required": bson.A{"title", "year", "booktitle", "publisher_id"}},
		bson.M{"properties": bson.M{"entry_type": bson.M{"enum": bson.A{"inproceedings"}}}, "required": bson.A{"title", "year", "booktitle"}},
		bson.M{"properties": bson.M{"entry_type": bson.M{"enum": bson.A{"manual"}}}, "required": bson.A{"title"}},
		bson.M{"properties": bson.M{"entry_type": bson.M{"enum": bson.A{"mastersthesis"}}}, "required": bson.A{"title", "year", "school_id"}},
		bson.M{"properties": bson.M{"entry_type": bson.M{"enum": bson.A{"misc"}}}},
		bson.M{"properties": bson.M{"entry_type": bson.M{"enum": bson.A{"phdthesis"}}}, "required": bson.A{"title", "year", "school_id"}},
		bson.M{"properties": bson.M{"entry_type": bson.M{"enum": bson.A{"proceedings"}}}, "required": bson.A{"title", "year"}},
		bson.M{"properties": bson.M{"entry_type": bson.M{"enum": bson.A{"techreport"}}}, "required": bson.A{"title", "year", "institution_id"}},
		bson.M{"properties": bson.M{"entry_type": bson.M{"enum": bson.A{"unpublished"}}}, "required": bson.A{"title", "note"}},
	}
	return bson.M{
		"bsonType":             "object",
		"required":             bson.A{"citekey", "entry_type", "created_at"},
		"additionalProperties": false,
		"properties":           properties,
		"oneOf":                oneOf,
	}
}

func peopleValidator() bson.M {
	return bson.M{
		"bsonType":             "object",
		"required":             bson.A{"family_name", "normalized_key", "created_at"},
		"additionalProperties": false,
		"properties": bson.M{
			"_id":            bson.M{"bsonType": "objectId"},
			"family_name":    bson.M{"bsonType": "string", "minLength": 1},
			"given_names":    bson.M{"bsonType": "string"},
			"suffix":         bson.M{"bsonType": "string"},
			"normalized_key": bson.M{"bsonType": "string", "minLength": 1},
			"created_at":     bson.M{"bsonType": "date"},
		},
	}
}

func entryRoleValidator() bson.M {
	return bson.M{
		"bsonType":             "object",
		"required":             bson.A{"entry_id", "person_id", "position"},
		"additionalProperties": false,
		"properties": bson.M{
			"_id":       bson.M{"bsonType": "objectId"},
			"entry_id":  bson.M{"bsonType": "objectId"},
			"person_id": bson.M{"bsonType": "objectId"},
			"position":  bson.M{"bsonType": intOrLong(), "minimum": 0},
		},
	}
}

func namedTableValidator(extraProps bson.M, extraReq []string) bson.M {
	props := bson.M{
		"_id":        bson.M{"bsonType": "objectId"},
		"name":       bson.M{"bsonType": "string", "minLength": 1},
		"created_at": bson.M{"bsonType": "date"},
	}
	for k, v := range extraProps {
		props[k] = v
	}
	req := bson.A{"name", "created_at"}
	for _, r := range extraReq {
		req = append(req, r)
	}
	return bson.M{
		"bsonType":             "object",
		"required":             req,
		"additionalProperties": false,
		"properties":           props,
	}
}

func addressesValidator() bson.M {
	return bson.M{
		"bsonType":             "object",
		"required":             bson.A{"text", "created_at"},
		"additionalProperties": false,
		"properties": bson.M{
			"_id":        bson.M{"bsonType": "objectId"},
			"text":       bson.M{"bsonType": "string", "minLength": 1},
			"created_at": bson.M{"bsonType": "date"},
		},
	}
}
