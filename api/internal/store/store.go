// Package store is the Mongo data-access layer for the bibliography
// collections (entries plus the lookup tables and entry-role join tables). It
// shoulders the impedance mismatch between JSON-in/JSON-out handlers and the
// $jsonSchema validators on each collection: converting hex strings to
// ObjectIDs, stripping disallowed keys, and stamping created_at/updated_at so
// inserts and updates pass strict validation.
package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ErrNotFound is returned when a document does not exist (get/update/delete by
// id). Handlers map it to 404.
var ErrNotFound = errors.New("not found")

// Store provides CRUD access to the bibliography collections in a single Mongo
// database.
type Store struct {
	db *mongo.Database
}

// New returns a Store backed by db.
func New(db *mongo.Database) *Store {
	return &Store{db: db}
}

// ObjectId-typed fields per collection. Hex strings on incoming JSON are
// converted to bson.ObjectID before insert/update so the $jsonSchema validator
// accepts them.
var (
	entryObjectIDFields     = []string{"crossref_id", "journal_id", "publisher_id", "series_id", "school_id", "institution_id", "organization_id", "address_id"}
	entryRoleObjectIDFields = []string{"entry_id", "person_id"}
)

// Allowed property sets per lookup-table validator. Mongo's
// additionalProperties:false rejects anything outside these, including
// updated_at — so we strip unknown keys before update.
var (
	peopleAllowed       = map[string]bool{"family_name": true, "given_names": true, "suffix": true, "normalized_key": true, "created_at": true}
	journalsAllowed     = map[string]bool{"name": true, "created_at": true}
	publishersAllowed   = map[string]bool{"name": true, "created_at": true}
	seriesAllowed       = map[string]bool{"name": true, "created_at": true}
	institutionsAllowed = map[string]bool{"name": true, "kind": true, "created_at": true}
	addressesAllowed    = map[string]bool{"text": true, "created_at": true}
	entryRoleAllowed    = map[string]bool{"entry_id": true, "person_id": true, "position": true}
)

// ---------------- entries -------------------------------------------------

// ListEntries returns a page of entries newest-first with the total count.
func (s *Store) ListEntries(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return s.listCollection(ctx, "entries", page, pageSize)
}

// GetEntry fetches one entry by hex id, or ErrNotFound.
func (s *Store) GetEntry(ctx context.Context, idHex string) (map[string]any, error) {
	return s.getByID(ctx, "entries", idHex)
}

// CountEntries counts entries matching filter (nil = all).
func (s *Store) CountEntries(ctx context.Context, filter map[string]any) (int64, error) {
	return s.countCollection(ctx, "entries", filter)
}

// CreateEntry inserts an entry. FK hex fields are converted to ObjectIDs and
// created_at/updated_at are stamped so the entries $jsonSchema validator
// accepts the document.
func (s *Store) CreateEntry(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	if data == nil {
		return "", nil, errors.New("data is required")
	}
	if err := convertObjectIDFields(data, entryObjectIDFields); err != nil {
		return "", nil, err
	}
	now := time.Now().UTC()
	if _, ok := data["created_at"]; !ok {
		data["created_at"] = now
	}
	data["updated_at"] = now
	return s.insertOne(ctx, "entries", data)
}

// UpdateEntry applies a $set to the entry. _id and created_at are stripped
// (immutable), FK hex fields are converted, and updated_at is refreshed.
func (s *Store) UpdateEntry(ctx context.Context, idHex string, data map[string]any) (map[string]any, error) {
	if data == nil {
		return nil, errors.New("data is required")
	}
	delete(data, "_id")
	delete(data, "created_at")
	if err := convertObjectIDFields(data, entryObjectIDFields); err != nil {
		return nil, err
	}
	data["updated_at"] = time.Now().UTC()
	return s.updateByID(ctx, "entries", idHex, data)
}

// DeleteEntry removes one entry by hex id, or ErrNotFound.
func (s *Store) DeleteEntry(ctx context.Context, idHex string) error {
	return s.deleteByID(ctx, "entries", idHex)
}

// SearchEntries does a whole-collection free-text search across the README's
// four facets: title/booktitle/abstract/keywords on the entry itself, plus
// "publication" (resolved via journals.name) and "author" (resolved via
// people -> entry_authors). Case-insensitive substring; the term is escaped so
// it can't be interpreted as a regex.
func (s *Store) SearchEntries(ctx context.Context, term string, page, pageSize int) ([]map[string]any, int64, error) {
	rx := bson.M{"$regex": regexp.QuoteMeta(term), "$options": "i"}

	journalIDs, err := s.idsWhere(ctx, "journals", bson.M{"name": rx})
	if err != nil {
		return nil, 0, err
	}
	personIDs, err := s.idsWhere(ctx, "people", bson.M{"$or": []bson.M{{"family_name": rx}, {"given_names": rx}}})
	if err != nil {
		return nil, 0, err
	}
	var entryIDs []bson.ObjectID
	if len(personIDs) > 0 {
		entryIDs, err = s.entryIDsByPersons(ctx, personIDs)
		if err != nil {
			return nil, 0, err
		}
	}

	or := []bson.M{
		{"title": rx},
		{"booktitle": rx},
		{"abstract": rx},
		{"keywords": rx},
	}
	if len(journalIDs) > 0 {
		or = append(or, bson.M{"journal_id": bson.M{"$in": journalIDs}})
	}
	if len(entryIDs) > 0 {
		or = append(or, bson.M{"_id": bson.M{"$in": entryIDs}})
	}
	filter := bson.M{"$or": or}

	col := s.db.Collection("entries")
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cur, err := col.Find(ctx, filter, options.Find().
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)).
		SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	out := []map[string]any{}
	for cur.Next(ctx) {
		var doc map[string]any
		if err := cur.Decode(&doc); err != nil {
			return nil, 0, err
		}
		out = append(out, doc)
	}
	return out, total, cur.Err()
}

// idsWhere returns the _id ObjectIDs of documents in coll matching filter,
// projecting only _id to keep the round trip cheap.
func (s *Store) idsWhere(ctx context.Context, coll string, filter bson.M) ([]bson.ObjectID, error) {
	cur, err := s.db.Collection(coll).Find(ctx, filter, options.Find().SetProjection(bson.M{"_id": 1}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []bson.ObjectID
	for cur.Next(ctx) {
		var d struct {
			ID bson.ObjectID `bson:"_id"`
		}
		if err := cur.Decode(&d); err != nil {
			return nil, err
		}
		out = append(out, d.ID)
	}
	return out, cur.Err()
}

// entryIDsByPersons resolves entry_authors join rows for the given people into
// the distinct set of entry _ids they author.
func (s *Store) entryIDsByPersons(ctx context.Context, personIDs []bson.ObjectID) ([]bson.ObjectID, error) {
	cur, err := s.db.Collection("entry_authors").Find(ctx,
		bson.M{"person_id": bson.M{"$in": personIDs}},
		options.Find().SetProjection(bson.M{"entry_id": 1}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	seen := map[bson.ObjectID]bool{}
	var out []bson.ObjectID
	for cur.Next(ctx) {
		var d struct {
			EntryID bson.ObjectID `bson:"entry_id"`
		}
		if err := cur.Decode(&d); err != nil {
			return nil, err
		}
		if !seen[d.EntryID] {
			seen[d.EntryID] = true
			out = append(out, d.EntryID)
		}
	}
	return out, cur.Err()
}

// ---------------- people --------------------------------------------------

// ListPeople returns a page of people newest-first with the total count.
func (s *Store) ListPeople(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return s.listCollection(ctx, "people", page, pageSize)
}

// GetPerson fetches one person by hex id, or ErrNotFound.
func (s *Store) GetPerson(ctx context.Context, idHex string) (map[string]any, error) {
	return s.getByID(ctx, "people", idHex)
}

// CountPeople counts people matching filter (nil = all).
func (s *Store) CountPeople(ctx context.Context, filter map[string]any) (int64, error) {
	return s.countCollection(ctx, "people", filter)
}

// CreatePerson inserts a person, dropping keys outside the people validator's
// allowed set.
func (s *Store) CreatePerson(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return s.createLookup(ctx, "people", data, peopleAllowed)
}

// UpdatePerson applies a $set to a person, dropping disallowed keys.
func (s *Store) UpdatePerson(ctx context.Context, idHex string, data map[string]any) (map[string]any, error) {
	return s.updateLookup(ctx, "people", idHex, data, peopleAllowed)
}

// DeletePerson removes one person by hex id, or ErrNotFound.
func (s *Store) DeletePerson(ctx context.Context, idHex string) error {
	return s.deleteByID(ctx, "people", idHex)
}

// ---------------- journals ------------------------------------------------

// ListJournals returns a page of journals newest-first with the total count.
func (s *Store) ListJournals(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return s.listCollection(ctx, "journals", page, pageSize)
}

// GetJournal fetches one journal by hex id, or ErrNotFound.
func (s *Store) GetJournal(ctx context.Context, idHex string) (map[string]any, error) {
	return s.getByID(ctx, "journals", idHex)
}

// CountJournals counts journals matching filter (nil = all).
func (s *Store) CountJournals(ctx context.Context, filter map[string]any) (int64, error) {
	return s.countCollection(ctx, "journals", filter)
}

// CreateJournal inserts a journal, dropping disallowed keys.
func (s *Store) CreateJournal(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return s.createLookup(ctx, "journals", data, journalsAllowed)
}

// UpdateJournal applies a $set to a journal, dropping disallowed keys.
func (s *Store) UpdateJournal(ctx context.Context, idHex string, data map[string]any) (map[string]any, error) {
	return s.updateLookup(ctx, "journals", idHex, data, journalsAllowed)
}

// DeleteJournal removes one journal by hex id, or ErrNotFound.
func (s *Store) DeleteJournal(ctx context.Context, idHex string) error {
	return s.deleteByID(ctx, "journals", idHex)
}

// ---------------- publishers ----------------------------------------------

// ListPublishers returns a page of publishers newest-first with the total count.
func (s *Store) ListPublishers(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return s.listCollection(ctx, "publishers", page, pageSize)
}

// GetPublisher fetches one publisher by hex id, or ErrNotFound.
func (s *Store) GetPublisher(ctx context.Context, idHex string) (map[string]any, error) {
	return s.getByID(ctx, "publishers", idHex)
}

// CountPublishers counts publishers matching filter (nil = all).
func (s *Store) CountPublishers(ctx context.Context, filter map[string]any) (int64, error) {
	return s.countCollection(ctx, "publishers", filter)
}

// CreatePublisher inserts a publisher, dropping disallowed keys.
func (s *Store) CreatePublisher(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return s.createLookup(ctx, "publishers", data, publishersAllowed)
}

// UpdatePublisher applies a $set to a publisher, dropping disallowed keys.
func (s *Store) UpdatePublisher(ctx context.Context, idHex string, data map[string]any) (map[string]any, error) {
	return s.updateLookup(ctx, "publishers", idHex, data, publishersAllowed)
}

// DeletePublisher removes one publisher by hex id, or ErrNotFound.
func (s *Store) DeletePublisher(ctx context.Context, idHex string) error {
	return s.deleteByID(ctx, "publishers", idHex)
}

// ---------------- institutions --------------------------------------------

// ListInstitutions returns a page of institutions newest-first with the total count.
func (s *Store) ListInstitutions(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return s.listCollection(ctx, "institutions", page, pageSize)
}

// GetInstitution fetches one institution by hex id, or ErrNotFound.
func (s *Store) GetInstitution(ctx context.Context, idHex string) (map[string]any, error) {
	return s.getByID(ctx, "institutions", idHex)
}

// CountInstitutions counts institutions matching filter (nil = all).
func (s *Store) CountInstitutions(ctx context.Context, filter map[string]any) (int64, error) {
	return s.countCollection(ctx, "institutions", filter)
}

// CreateInstitution inserts an institution, dropping disallowed keys.
func (s *Store) CreateInstitution(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return s.createLookup(ctx, "institutions", data, institutionsAllowed)
}

// UpdateInstitution applies a $set to an institution, dropping disallowed keys.
func (s *Store) UpdateInstitution(ctx context.Context, idHex string, data map[string]any) (map[string]any, error) {
	return s.updateLookup(ctx, "institutions", idHex, data, institutionsAllowed)
}

// DeleteInstitution removes one institution by hex id, or ErrNotFound.
func (s *Store) DeleteInstitution(ctx context.Context, idHex string) error {
	return s.deleteByID(ctx, "institutions", idHex)
}

// ---------------- series --------------------------------------------------

// ListSeries returns a page of series newest-first with the total count.
func (s *Store) ListSeries(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return s.listCollection(ctx, "series", page, pageSize)
}

// GetSeries fetches one series by hex id, or ErrNotFound.
func (s *Store) GetSeries(ctx context.Context, idHex string) (map[string]any, error) {
	return s.getByID(ctx, "series", idHex)
}

// CountSeries counts series matching filter (nil = all).
func (s *Store) CountSeries(ctx context.Context, filter map[string]any) (int64, error) {
	return s.countCollection(ctx, "series", filter)
}

// CreateSeries inserts a series, dropping disallowed keys.
func (s *Store) CreateSeries(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return s.createLookup(ctx, "series", data, seriesAllowed)
}

// UpdateSeries applies a $set to a series, dropping disallowed keys.
func (s *Store) UpdateSeries(ctx context.Context, idHex string, data map[string]any) (map[string]any, error) {
	return s.updateLookup(ctx, "series", idHex, data, seriesAllowed)
}

// DeleteSeries removes one series by hex id, or ErrNotFound.
func (s *Store) DeleteSeries(ctx context.Context, idHex string) error {
	return s.deleteByID(ctx, "series", idHex)
}

// ---------------- addresses -----------------------------------------------

// ListAddresses returns a page of addresses newest-first with the total count.
func (s *Store) ListAddresses(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return s.listCollection(ctx, "addresses", page, pageSize)
}

// GetAddress fetches one address by hex id, or ErrNotFound.
func (s *Store) GetAddress(ctx context.Context, idHex string) (map[string]any, error) {
	return s.getByID(ctx, "addresses", idHex)
}

// CountAddresses counts addresses matching filter (nil = all).
func (s *Store) CountAddresses(ctx context.Context, filter map[string]any) (int64, error) {
	return s.countCollection(ctx, "addresses", filter)
}

// CreateAddress inserts an address, dropping disallowed keys.
func (s *Store) CreateAddress(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return s.createLookup(ctx, "addresses", data, addressesAllowed)
}

// UpdateAddress applies a $set to an address, dropping disallowed keys.
func (s *Store) UpdateAddress(ctx context.Context, idHex string, data map[string]any) (map[string]any, error) {
	return s.updateLookup(ctx, "addresses", idHex, data, addressesAllowed)
}

// DeleteAddress removes one address by hex id, or ErrNotFound.
func (s *Store) DeleteAddress(ctx context.Context, idHex string) error {
	return s.deleteByID(ctx, "addresses", idHex)
}

// ---------------- entry_authors / entry_editors ---------------------------

// ListEntryAuthors returns a page of entry-author join rows newest-first with the total count.
func (s *Store) ListEntryAuthors(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return s.listCollection(ctx, "entry_authors", page, pageSize)
}

// GetEntryAuthor fetches one entry-author join row by hex id, or ErrNotFound.
func (s *Store) GetEntryAuthor(ctx context.Context, idHex string) (map[string]any, error) {
	return s.getByID(ctx, "entry_authors", idHex)
}

// CountEntryAuthors counts entry-author join rows matching filter (nil = all).
func (s *Store) CountEntryAuthors(ctx context.Context, filter map[string]any) (int64, error) {
	return s.countCollection(ctx, "entry_authors", filter)
}

// CreateEntryAuthor inserts an entry-author join row, converting the entry_id
// and person_id hex FKs to ObjectIDs.
func (s *Store) CreateEntryAuthor(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return s.createEntryRole(ctx, "entry_authors", data)
}

// UpdateEntryAuthor applies a $set to an entry-author join row, converting FK hexes.
func (s *Store) UpdateEntryAuthor(ctx context.Context, idHex string, data map[string]any) (map[string]any, error) {
	return s.updateEntryRole(ctx, "entry_authors", idHex, data)
}

// DeleteEntryAuthor removes one entry-author join row by hex id, or ErrNotFound.
func (s *Store) DeleteEntryAuthor(ctx context.Context, idHex string) error {
	return s.deleteByID(ctx, "entry_authors", idHex)
}

// ListEntryEditors returns a page of entry-editor join rows newest-first with the total count.
func (s *Store) ListEntryEditors(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return s.listCollection(ctx, "entry_editors", page, pageSize)
}

// GetEntryEditor fetches one entry-editor join row by hex id, or ErrNotFound.
func (s *Store) GetEntryEditor(ctx context.Context, idHex string) (map[string]any, error) {
	return s.getByID(ctx, "entry_editors", idHex)
}

// CountEntryEditors counts entry-editor join rows matching filter (nil = all).
func (s *Store) CountEntryEditors(ctx context.Context, filter map[string]any) (int64, error) {
	return s.countCollection(ctx, "entry_editors", filter)
}

// CreateEntryEditor inserts an entry-editor join row, converting the entry_id
// and person_id hex FKs to ObjectIDs.
func (s *Store) CreateEntryEditor(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return s.createEntryRole(ctx, "entry_editors", data)
}

// UpdateEntryEditor applies a $set to an entry-editor join row, converting FK hexes.
func (s *Store) UpdateEntryEditor(ctx context.Context, idHex string, data map[string]any) (map[string]any, error) {
	return s.updateEntryRole(ctx, "entry_editors", idHex, data)
}

// DeleteEntryEditor removes one entry-editor join row by hex id, or ErrNotFound.
func (s *Store) DeleteEntryEditor(ctx context.Context, idHex string) error {
	return s.deleteByID(ctx, "entry_editors", idHex)
}

// ---------------- internal helpers ----------------------------------------

// listCollection returns one page of a collection sorted newest-first
// (created_at desc, _id desc as a stable tiebreaker) plus the unfiltered total.
func (s *Store) listCollection(ctx context.Context, name string, page, pageSize int) ([]map[string]any, int64, error) {
	col := s.db.Collection(name)
	total, err := col.CountDocuments(ctx, bson.M{})
	if err != nil {
		return nil, 0, err
	}
	skip := int64((page - 1) * pageSize)
	limit := int64(pageSize)
	cur, err := col.Find(ctx, bson.M{}, options.Find().
		SetSkip(skip).
		SetLimit(limit).
		SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)

	out := []map[string]any{}
	for cur.Next(ctx) {
		var doc map[string]any
		if err := cur.Decode(&doc); err != nil {
			return nil, 0, err
		}
		out = append(out, doc)
	}
	return out, total, cur.Err()
}

// getByID fetches a document by hex _id. A malformed hex yields an "invalid
// id" error; a missing document yields ErrNotFound.
func (s *Store) getByID(ctx context.Context, name, idHex string) (map[string]any, error) {
	oid, err := bson.ObjectIDFromHex(idHex)
	if err != nil {
		return nil, fmt.Errorf("invalid id: %w", err)
	}
	var doc map[string]any
	err = s.db.Collection(name).FindOne(ctx, bson.M{"_id": oid}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return doc, err
}

// countCollection counts documents matching filter; a nil filter counts all.
func (s *Store) countCollection(ctx context.Context, name string, filter map[string]any) (int64, error) {
	if filter == nil {
		filter = map[string]any{}
	}
	return s.db.Collection(name).CountDocuments(ctx, filter)
}

// insertOne inserts data and returns the new id (hex) plus the document with
// its generated _id populated, so callers can echo the created object back.
func (s *Store) insertOne(ctx context.Context, name string, data map[string]any) (string, map[string]any, error) {
	res, err := s.db.Collection(name).InsertOne(ctx, data)
	if err != nil {
		return "", nil, err
	}
	oid, _ := res.InsertedID.(bson.ObjectID)
	data["_id"] = oid
	return oid.Hex(), data, nil
}

// updateByID $sets data on the document with the given hex id and returns the
// post-update document. Errors on bad hex, empty data, or ErrNotFound.
func (s *Store) updateByID(ctx context.Context, name, idHex string, data map[string]any) (map[string]any, error) {
	oid, err := bson.ObjectIDFromHex(idHex)
	if err != nil {
		return nil, fmt.Errorf("invalid id: %w", err)
	}
	if len(data) == 0 {
		return nil, errors.New("no updatable fields provided")
	}
	var doc map[string]any
	err = s.db.Collection(name).FindOneAndUpdate(
		ctx,
		bson.M{"_id": oid},
		bson.M{"$set": data},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return doc, err
}

// deleteByID removes the document with the given hex id, returning ErrNotFound
// when nothing matched.
func (s *Store) deleteByID(ctx context.Context, name, idHex string) error {
	oid, err := bson.ObjectIDFromHex(idHex)
	if err != nil {
		return fmt.Errorf("invalid id: %w", err)
	}
	res, err := s.db.Collection(name).DeleteOne(ctx, bson.M{"_id": oid})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrNotFound
	}
	return nil
}

// createLookup handles people + the named lookup tables (journals, publishers,
// series, institutions, addresses). All share: no FK ObjectIDs, created_at
// auto-stamped, validator's additionalProperties:false means client-sent keys
// outside the allowed set get dropped (otherwise insert rejects).
func (s *Store) createLookup(ctx context.Context, name string, data map[string]any, allowed map[string]bool) (string, map[string]any, error) {
	if data == nil {
		return "", nil, errors.New("data is required")
	}
	filterAllowed(data, allowed)
	if _, ok := data["created_at"]; !ok {
		data["created_at"] = time.Now().UTC()
	}
	return s.insertOne(ctx, name, data)
}

// updateLookup mirrors createLookup. These validators omit updated_at, so we
// deliberately don't set it — strict validation would reject.
func (s *Store) updateLookup(ctx context.Context, name, idHex string, data map[string]any, allowed map[string]bool) (map[string]any, error) {
	if data == nil {
		return nil, errors.New("data is required")
	}
	delete(data, "_id")
	delete(data, "created_at")
	filterAllowed(data, allowed)
	return s.updateByID(ctx, name, idHex, data)
}

// createEntryRole inserts into an entry-role join table (entry_authors /
// entry_editors): keys are restricted to the allowed set and entry_id/person_id
// hex strings are converted to ObjectIDs for the validator.
func (s *Store) createEntryRole(ctx context.Context, name string, data map[string]any) (string, map[string]any, error) {
	if data == nil {
		return "", nil, errors.New("data is required")
	}
	filterAllowed(data, entryRoleAllowed)
	if err := convertObjectIDFields(data, entryRoleObjectIDFields); err != nil {
		return "", nil, err
	}
	return s.insertOne(ctx, name, data)
}

// updateEntryRole mirrors createEntryRole for $set updates.
func (s *Store) updateEntryRole(ctx context.Context, name, idHex string, data map[string]any) (map[string]any, error) {
	if data == nil {
		return nil, errors.New("data is required")
	}
	delete(data, "_id")
	filterAllowed(data, entryRoleAllowed)
	if err := convertObjectIDFields(data, entryRoleObjectIDFields); err != nil {
		return nil, err
	}
	return s.updateByID(ctx, name, idHex, data)
}

// filterAllowed deletes any key of data not present in allowed, in place. This
// is what keeps client-sent extras from tripping the validator's
// additionalProperties:false.
func filterAllowed(data map[string]any, allowed map[string]bool) {
	for k := range data {
		if !allowed[k] {
			delete(data, k)
		}
	}
}

// IsDuplicateKey reports whether err is a Mongo duplicate-key (E11000) error,
// which handlers surface as 409 Conflict.
func IsDuplicateKey(err error) bool {
	return mongo.IsDuplicateKeyError(err)
}

// convertObjectIDFields rewrites the named string fields of doc from hex to
// bson.ObjectID in place. Absent, nil, or already-non-string values are left
// untouched; an unparseable hex returns an error naming the offending field.
func convertObjectIDFields(doc map[string]any, fields []string) error {
	for _, k := range fields {
		v, ok := doc[k]
		if !ok || v == nil {
			continue
		}
		s, isString := v.(string)
		if !isString {
			continue
		}
		oid, err := bson.ObjectIDFromHex(s)
		if err != nil {
			return fmt.Errorf("field %q: invalid ObjectID hex: %w", k, err)
		}
		doc[k] = oid
	}
	return nil
}
