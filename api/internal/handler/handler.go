// Package handler implements the API's two-endpoint surface: Query (read) and
// Mutate (write). Both take the resource and operation in the JSON body rather
// than the URL, so dispatch happens here in Go (see query.go / mutate.go).
// Writes additionally require the caller to be the single authorized writer.
package handler

import (
	"context"
	"encoding/json"
	"net/http"

	apigen "github.com/sam-caldwell/mongo-bib/api/internal/api"
	"github.com/sam-caldwell/mongo-bib/api/internal/auth"
)

// storeAPI is the slice of *store.Store the handler relies on. Declared here
// so unit tests can substitute a hand-rolled fake without standing up Mongo.
type storeAPI interface {
	ListEntries(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error)
	GetEntry(ctx context.Context, id string) (map[string]any, error)
	CountEntries(ctx context.Context, filter map[string]any) (int64, error)
	CreateEntry(ctx context.Context, data map[string]any) (string, map[string]any, error)
	UpdateEntry(ctx context.Context, id string, data map[string]any) (map[string]any, error)
	DeleteEntry(ctx context.Context, id string) error
	SearchEntries(ctx context.Context, term string, page, pageSize int) ([]map[string]any, int64, error)

	ListPeople(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error)
	GetPerson(ctx context.Context, id string) (map[string]any, error)
	CountPeople(ctx context.Context, filter map[string]any) (int64, error)
	CreatePerson(ctx context.Context, data map[string]any) (string, map[string]any, error)
	UpdatePerson(ctx context.Context, id string, data map[string]any) (map[string]any, error)
	DeletePerson(ctx context.Context, id string) error

	ListJournals(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error)
	GetJournal(ctx context.Context, id string) (map[string]any, error)
	CountJournals(ctx context.Context, filter map[string]any) (int64, error)
	CreateJournal(ctx context.Context, data map[string]any) (string, map[string]any, error)
	UpdateJournal(ctx context.Context, id string, data map[string]any) (map[string]any, error)
	DeleteJournal(ctx context.Context, id string) error

	ListPublishers(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error)
	GetPublisher(ctx context.Context, id string) (map[string]any, error)
	CountPublishers(ctx context.Context, filter map[string]any) (int64, error)
	CreatePublisher(ctx context.Context, data map[string]any) (string, map[string]any, error)
	UpdatePublisher(ctx context.Context, id string, data map[string]any) (map[string]any, error)
	DeletePublisher(ctx context.Context, id string) error

	ListInstitutions(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error)
	GetInstitution(ctx context.Context, id string) (map[string]any, error)
	CountInstitutions(ctx context.Context, filter map[string]any) (int64, error)
	CreateInstitution(ctx context.Context, data map[string]any) (string, map[string]any, error)
	UpdateInstitution(ctx context.Context, id string, data map[string]any) (map[string]any, error)
	DeleteInstitution(ctx context.Context, id string) error

	ListSeries(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error)
	GetSeries(ctx context.Context, id string) (map[string]any, error)
	CountSeries(ctx context.Context, filter map[string]any) (int64, error)
	CreateSeries(ctx context.Context, data map[string]any) (string, map[string]any, error)
	UpdateSeries(ctx context.Context, id string, data map[string]any) (map[string]any, error)
	DeleteSeries(ctx context.Context, id string) error

	ListAddresses(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error)
	GetAddress(ctx context.Context, id string) (map[string]any, error)
	CountAddresses(ctx context.Context, filter map[string]any) (int64, error)
	CreateAddress(ctx context.Context, data map[string]any) (string, map[string]any, error)
	UpdateAddress(ctx context.Context, id string, data map[string]any) (map[string]any, error)
	DeleteAddress(ctx context.Context, id string) error

	ListEntryAuthors(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error)
	GetEntryAuthor(ctx context.Context, id string) (map[string]any, error)
	CountEntryAuthors(ctx context.Context, filter map[string]any) (int64, error)
	CreateEntryAuthor(ctx context.Context, data map[string]any) (string, map[string]any, error)
	UpdateEntryAuthor(ctx context.Context, id string, data map[string]any) (map[string]any, error)
	DeleteEntryAuthor(ctx context.Context, id string) error

	ListEntryEditors(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error)
	GetEntryEditor(ctx context.Context, id string) (map[string]any, error)
	CountEntryEditors(ctx context.Context, filter map[string]any) (int64, error)
	CreateEntryEditor(ctx context.Context, data map[string]any) (string, map[string]any, error)
	UpdateEntryEditor(ctx context.Context, id string, data map[string]any) (map[string]any, error)
	DeleteEntryEditor(ctx context.Context, id string) error
}

// Handler implements the generated apigen.ServerInterface. authorizedWriter is
// the only GitHub login permitted to mutate; everyone else is read-only.
type Handler struct {
	store            storeAPI
	authorizedWriter string
}

// New constructs a Handler backed by s. authorizedWriter is the login Mutate
// enforces against; pass the value resolved from AUTHORIZED_WRITER.
func New(s storeAPI, authorizedWriter string) *Handler {
	return &Handler{store: s, authorizedWriter: authorizedWriter}
}

// Query handles read operations (list/get/count/search). It decodes the body
// with UseNumber so integers survive normalization, validates the resource and
// operation enums, normalizes any filter/sort numbers, then dispatches.
func (h *Handler) Query(w http.ResponseWriter, r *http.Request) {
	var req apigen.QueryRequest
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}
	if !req.Resource.Valid() {
		writeError(w, http.StatusBadRequest, "unknown resource: "+string(req.Resource))
		return
	}
	if !req.Operation.Valid() {
		writeError(w, http.StatusBadRequest, "unknown operation: "+string(req.Operation))
		return
	}
	if req.Filter != nil {
		m := normalizeNumbers(*req.Filter).(map[string]any)
		req.Filter = &m
	}
	if req.Sort != nil {
		m := normalizeNumbers(*req.Sort).(map[string]any)
		req.Sort = &m
	}
	h.dispatchQuery(w, r, &req)
}

// Mutate handles write operations (create/update/delete). It first enforces
// the writer gate — the request must be authenticated and the login must equal
// authorizedWriter — before decoding and dispatching. This is the sole
// authorization check for writes.
func (h *Handler) Mutate(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	// Writer gate: only the single authorized writer may mutate; all other
	// authenticated users are read-only.
	if user.Login != h.authorizedWriter {
		writeError(w, http.StatusForbidden, "user "+user.Login+" not authorized to write")
		return
	}

	var req apigen.MutateRequest
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}
	if !req.Resource.Valid() {
		writeError(w, http.StatusBadRequest, "unknown resource: "+string(req.Resource))
		return
	}
	if !req.Operation.Valid() {
		writeError(w, http.StatusBadRequest, "unknown operation: "+string(req.Operation))
		return
	}
	if req.Data != nil {
		m := normalizeNumbers(*req.Data).(map[string]any)
		req.Data = &m
	}
	h.dispatchMutate(w, r, &req)
}

// normalizeNumbers converts json.Number values (from UseNumber()) into int64
// when they look whole, else float64. JSON has no int/float distinction so
// year=1984 arrives as 1984.0 by default — BSON then ships it as double and the
// $jsonSchema validator rejects (year must be bsonType:int). Walking the tree
// here keeps the boundary cleanly typed for downstream collections.
func normalizeNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i
		}
		if f, err := x.Float64(); err == nil {
			return f
		}
		return x.String()
	case map[string]any:
		for k, vv := range x {
			x[k] = normalizeNumbers(vv)
		}
		return x
	case []any:
		for i, vv := range x {
			x[i] = normalizeNumbers(vv)
		}
		return x
	default:
		return v
	}
}

// AuthCallback is the OIDC redirect endpoint. It's a stub until OIDC login is
// implemented; the route exists so the generated interface stays satisfied.
func (h *Handler) AuthCallback(w http.ResponseWriter, r *http.Request, _ apigen.AuthCallbackParams) {
	writeError(w, http.StatusNotImplemented, "auth callback not implemented yet")
}

// writeJSON encodes body as JSON with the given status code.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// writeError emits the generated Error envelope with the given status.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, apigen.Error{Error: msg})
}

// ptr returns a pointer to v, for populating the optional pointer fields the
// generated response structs use.
func ptr[T any](v T) *T { return &v }
