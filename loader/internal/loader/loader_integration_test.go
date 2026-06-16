//go:build integration

package loader

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/sam-caldwell/mongo-bib/loader/internal/bibtex"
)

func testDB(t *testing.T) *mongo.Database {
	t.Helper()
	uri := os.Getenv("TEST_MONGODB_URI")
	if uri == "" {
		uri = "mongodb://localhost:27017/?directConnection=true"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		t.Skipf("mongo unavailable, skipping integration test: %v", err)
	}
	name := fmt.Sprintf("loader_it_%d", time.Now().UnixNano())
	db := client.Database(name)
	t.Cleanup(func() {
		_ = db.Drop(context.Background())
		_ = client.Disconnect(context.Background())
	})
	return db
}

func count(t *testing.T, db *mongo.Database, coll string) int64 {
	t.Helper()
	n, err := db.Collection(coll).CountDocuments(context.Background(), bson.M{})
	if err != nil {
		t.Fatalf("count %s: %v", coll, err)
	}
	return n
}

func sampleEntries() []bibtex.Entry {
	return []bibtex.Entry{
		{Type: "article", Key: "a", Fields: map[string]string{
			"_id": "uuid-a", "title": "Alpha", "year": "2020",
			"journal": "Nature", "author": "Smith, A. and Jones, B.",
			"keywords": "x, y, x", "abstract": "an abstract", "created": "2025-01-01T00:00:00Z",
		}},
		{Type: "book", Key: "b", Fields: map[string]string{
			"_id": "uuid-b", "title": "Beta", "year": "2019",
			"publisher": "Pearson", "address": "NYC", "author": "Doe, J.",
		}},
		{Type: "article", Key: "c", Fields: map[string]string{
			"_id": "uuid-c", "title": "Gamma", "year": "2020", // no journal → demote to misc
		}},
		{Type: "book", Key: "d", Fields: map[string]string{
			"_id": "uuid-d", "title": "Delta", "year": "2018",
			"publisher": "Pearson",                 // dup publisher → dedup
			"author":    "Smith, A. and Smith, A.", // dup person within entry + shared with entry a
		}},
	}
}

// Pointing at an unreachable Mongo exercises the error-propagation branches in
// the upsert helpers and loadOne without mocking the driver.
func TestLoadMongoErrorPaths(t *testing.T) {
	uri := "mongodb://127.0.0.1:1/?serverSelectionTimeoutMS=300&connectTimeoutMS=300&directConnection=true"
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = client.Disconnect(context.Background()) })
	l := New(client.Database("unreachable"), false)

	// Has a journal → first write is the journals upsert (covers upsert()).
	if err := l.Load(context.Background(), []bibtex.Entry{{Type: "article", Key: "k", Fields: map[string]string{
		"_id": "u", "title": "t", "year": "2020", "journal": "J",
	}}}); err == nil {
		t.Error("expected error: journal upsert against dead mongo")
	}
	// Bare misc → first write is the entry upsert (covers upsertEntry()).
	if err := l.Load(context.Background(), []bibtex.Entry{{Type: "misc", Key: "k2", Fields: map[string]string{
		"_id": "u2", "title": "t",
	}}}); err == nil {
		t.Error("expected error: entry upsert against dead mongo")
	}
}

func TestLoadIntegration(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()

	l := New(db, false)
	if err := l.Load(ctx, sampleEntries()); err != nil {
		t.Fatalf("load: %v", err)
	}

	checks := map[string]int64{
		"entries":       4,
		"journals":      1, // Nature
		"publishers":    1, // Pearson deduped across b,d
		"addresses":     1, // NYC
		"people":        3, // Smith, Jones, Doe (Smith deduped across a,d)
		"entry_authors": 4, // a:2 + b:1 + c:0 + d:1 (within-entry dup collapsed)
	}
	for coll, want := range checks {
		if got := count(t, db, coll); got != want {
			t.Errorf("after load: %s=%d want %d", coll, got, want)
		}
	}

	// Demoted entry stored as misc.
	var gamma struct {
		EntryType string `bson:"entry_type"`
	}
	if err := db.Collection("entries").FindOne(ctx, bson.M{"citekey": "uuid-c"}).Decode(&gamma); err != nil {
		t.Fatalf("find gamma: %v", err)
	}
	if gamma.EntryType != "misc" {
		t.Errorf("gamma demoted entry_type=%q want misc", gamma.EntryType)
	}

	// Alpha keeps its journal_id and deduped keywords.
	var alpha struct {
		JournalID *bson.ObjectID `bson:"journal_id"`
		Keywords  []string       `bson:"keywords"`
		Abstract  string         `bson:"abstract"`
	}
	if err := db.Collection("entries").FindOne(ctx, bson.M{"citekey": "uuid-a"}).Decode(&alpha); err != nil {
		t.Fatalf("find alpha: %v", err)
	}
	if alpha.JournalID == nil {
		t.Error("alpha missing journal_id")
	}
	if len(alpha.Keywords) != 2 {
		t.Errorf("alpha keywords=%v want 2 (deduped)", alpha.Keywords)
	}
	if alpha.Abstract != "an abstract" {
		t.Errorf("alpha abstract=%q", alpha.Abstract)
	}

	// Idempotency: a second load must not change any counts.
	l2 := New(db, false)
	if err := l2.Load(ctx, sampleEntries()); err != nil {
		t.Fatalf("reload: %v", err)
	}
	for coll, want := range checks {
		if got := count(t, db, coll); got != want {
			t.Errorf("after reload: %s=%d want %d (not idempotent)", coll, got, want)
		}
	}
}
