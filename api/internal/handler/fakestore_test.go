package handler

import (
	"context"

	"github.com/sam-caldwell/mongo-bib/api/internal/store"
)

// fakeStore is a single, configurable storeAPI implementation. Tests dial in
// the response per call group: list/get/count/create/update/delete are stubbed
// against three knobs (docs, err, dupKey). The same body services every
// resource; nothing here depends on the resource label.
type fakeStore struct {
	listDocs    []map[string]any
	listTotal   int64
	listErr     error
	getDoc      map[string]any
	getErr      error
	countTotal  int64
	countErr    error
	createID    string
	createDoc   map[string]any
	createErr   error
	updateDoc   map[string]any
	updateErr   error
	deleteErr   error
	searchDocs  []map[string]any
	searchTotal int64
	searchErr   error

	// calls records per-method invocations for assertions where needed.
	calls map[string]int
}

func newFakeStore() *fakeStore { return &fakeStore{calls: map[string]int{}} }

func (f *fakeStore) bump(name string) { f.calls[name]++ }

func (f *fakeStore) list(name string) ([]map[string]any, int64, error) {
	f.bump(name)
	return f.listDocs, f.listTotal, f.listErr
}
func (f *fakeStore) get(name string) (map[string]any, error) {
	f.bump(name)
	return f.getDoc, f.getErr
}
func (f *fakeStore) count(name string) (int64, error) {
	f.bump(name)
	return f.countTotal, f.countErr
}
func (f *fakeStore) create(name string) (string, map[string]any, error) {
	f.bump(name)
	return f.createID, f.createDoc, f.createErr
}
func (f *fakeStore) update(name string) (map[string]any, error) {
	f.bump(name)
	return f.updateDoc, f.updateErr
}
func (f *fakeStore) delete(name string) error {
	f.bump(name)
	return f.deleteErr
}

// --- entries --------------------------------------------------------------
func (f *fakeStore) ListEntries(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return f.list("ListEntries")
}
func (f *fakeStore) GetEntry(ctx context.Context, id string) (map[string]any, error) {
	return f.get("GetEntry")
}
func (f *fakeStore) CountEntries(ctx context.Context, filter map[string]any) (int64, error) {
	return f.count("CountEntries")
}
func (f *fakeStore) CreateEntry(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return f.create("CreateEntry")
}
func (f *fakeStore) UpdateEntry(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	return f.update("UpdateEntry")
}
func (f *fakeStore) DeleteEntry(ctx context.Context, id string) error {
	return f.delete("DeleteEntry")
}
func (f *fakeStore) SearchEntries(ctx context.Context, term string, page, pageSize int) ([]map[string]any, int64, error) {
	f.bump("SearchEntries")
	return f.searchDocs, f.searchTotal, f.searchErr
}

// --- people --------------------------------------------------------------
func (f *fakeStore) ListPeople(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return f.list("ListPeople")
}
func (f *fakeStore) GetPerson(ctx context.Context, id string) (map[string]any, error) {
	return f.get("GetPerson")
}
func (f *fakeStore) CountPeople(ctx context.Context, filter map[string]any) (int64, error) {
	return f.count("CountPeople")
}
func (f *fakeStore) CreatePerson(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return f.create("CreatePerson")
}
func (f *fakeStore) UpdatePerson(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	return f.update("UpdatePerson")
}
func (f *fakeStore) DeletePerson(ctx context.Context, id string) error {
	return f.delete("DeletePerson")
}

// --- journals ------------------------------------------------------------
func (f *fakeStore) ListJournals(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return f.list("ListJournals")
}
func (f *fakeStore) GetJournal(ctx context.Context, id string) (map[string]any, error) {
	return f.get("GetJournal")
}
func (f *fakeStore) CountJournals(ctx context.Context, filter map[string]any) (int64, error) {
	return f.count("CountJournals")
}
func (f *fakeStore) CreateJournal(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return f.create("CreateJournal")
}
func (f *fakeStore) UpdateJournal(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	return f.update("UpdateJournal")
}
func (f *fakeStore) DeleteJournal(ctx context.Context, id string) error {
	return f.delete("DeleteJournal")
}

// --- publishers ----------------------------------------------------------
func (f *fakeStore) ListPublishers(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return f.list("ListPublishers")
}
func (f *fakeStore) GetPublisher(ctx context.Context, id string) (map[string]any, error) {
	return f.get("GetPublisher")
}
func (f *fakeStore) CountPublishers(ctx context.Context, filter map[string]any) (int64, error) {
	return f.count("CountPublishers")
}
func (f *fakeStore) CreatePublisher(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return f.create("CreatePublisher")
}
func (f *fakeStore) UpdatePublisher(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	return f.update("UpdatePublisher")
}
func (f *fakeStore) DeletePublisher(ctx context.Context, id string) error {
	return f.delete("DeletePublisher")
}

// --- institutions --------------------------------------------------------
func (f *fakeStore) ListInstitutions(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return f.list("ListInstitutions")
}
func (f *fakeStore) GetInstitution(ctx context.Context, id string) (map[string]any, error) {
	return f.get("GetInstitution")
}
func (f *fakeStore) CountInstitutions(ctx context.Context, filter map[string]any) (int64, error) {
	return f.count("CountInstitutions")
}
func (f *fakeStore) CreateInstitution(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return f.create("CreateInstitution")
}
func (f *fakeStore) UpdateInstitution(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	return f.update("UpdateInstitution")
}
func (f *fakeStore) DeleteInstitution(ctx context.Context, id string) error {
	return f.delete("DeleteInstitution")
}

// --- series --------------------------------------------------------------
func (f *fakeStore) ListSeries(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return f.list("ListSeries")
}
func (f *fakeStore) GetSeries(ctx context.Context, id string) (map[string]any, error) {
	return f.get("GetSeries")
}
func (f *fakeStore) CountSeries(ctx context.Context, filter map[string]any) (int64, error) {
	return f.count("CountSeries")
}
func (f *fakeStore) CreateSeries(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return f.create("CreateSeries")
}
func (f *fakeStore) UpdateSeries(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	return f.update("UpdateSeries")
}
func (f *fakeStore) DeleteSeries(ctx context.Context, id string) error {
	return f.delete("DeleteSeries")
}

// --- addresses -----------------------------------------------------------
func (f *fakeStore) ListAddresses(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return f.list("ListAddresses")
}
func (f *fakeStore) GetAddress(ctx context.Context, id string) (map[string]any, error) {
	return f.get("GetAddress")
}
func (f *fakeStore) CountAddresses(ctx context.Context, filter map[string]any) (int64, error) {
	return f.count("CountAddresses")
}
func (f *fakeStore) CreateAddress(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return f.create("CreateAddress")
}
func (f *fakeStore) UpdateAddress(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	return f.update("UpdateAddress")
}
func (f *fakeStore) DeleteAddress(ctx context.Context, id string) error {
	return f.delete("DeleteAddress")
}

// --- entry_authors / entry_editors --------------------------------------
func (f *fakeStore) ListEntryAuthors(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return f.list("ListEntryAuthors")
}
func (f *fakeStore) GetEntryAuthor(ctx context.Context, id string) (map[string]any, error) {
	return f.get("GetEntryAuthor")
}
func (f *fakeStore) CountEntryAuthors(ctx context.Context, filter map[string]any) (int64, error) {
	return f.count("CountEntryAuthors")
}
func (f *fakeStore) CreateEntryAuthor(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return f.create("CreateEntryAuthor")
}
func (f *fakeStore) UpdateEntryAuthor(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	return f.update("UpdateEntryAuthor")
}
func (f *fakeStore) DeleteEntryAuthor(ctx context.Context, id string) error {
	return f.delete("DeleteEntryAuthor")
}
func (f *fakeStore) ListEntryEditors(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error) {
	return f.list("ListEntryEditors")
}
func (f *fakeStore) GetEntryEditor(ctx context.Context, id string) (map[string]any, error) {
	return f.get("GetEntryEditor")
}
func (f *fakeStore) CountEntryEditors(ctx context.Context, filter map[string]any) (int64, error) {
	return f.count("CountEntryEditors")
}
func (f *fakeStore) CreateEntryEditor(ctx context.Context, data map[string]any) (string, map[string]any, error) {
	return f.create("CreateEntryEditor")
}
func (f *fakeStore) UpdateEntryEditor(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	return f.update("UpdateEntryEditor")
}
func (f *fakeStore) DeleteEntryEditor(ctx context.Context, id string) error {
	return f.delete("DeleteEntryEditor")
}

// compile-time interface check
var _ storeAPI = (*fakeStore)(nil)

// re-export sentinels to keep test files internal-package-free.
var (
	errNotFound = store.ErrNotFound
)
