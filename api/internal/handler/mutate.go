package handler

import (
	"context"
	"errors"
	"net/http"

	apigen "github.com/sam-caldwell/mongo-bib/api/internal/api"
	"github.com/sam-caldwell/mongo-bib/api/internal/store"
)

// mutateOps bundles the write-side store methods for a single resource,
// mirroring queryOps so the dispatcher can run create/update/delete uniformly.
type mutateOps struct {
	label  string
	create func(ctx context.Context, data map[string]any) (string, map[string]any, error)
	update func(ctx context.Context, id string, data map[string]any) (map[string]any, error)
	delete func(ctx context.Context, id string) error
}

// mutateOpsFor maps a resource to its write-side store methods, or returns nil
// for an unknown resource (caller responds 501).
func (h *Handler) mutateOpsFor(res apigen.Resource) *mutateOps {
	switch res {
	case apigen.Entries:
		return &mutateOps{"entry", h.store.CreateEntry, h.store.UpdateEntry, h.store.DeleteEntry}
	case apigen.People:
		return &mutateOps{"person", h.store.CreatePerson, h.store.UpdatePerson, h.store.DeletePerson}
	case apigen.Journals:
		return &mutateOps{"journal", h.store.CreateJournal, h.store.UpdateJournal, h.store.DeleteJournal}
	case apigen.Publishers:
		return &mutateOps{"publisher", h.store.CreatePublisher, h.store.UpdatePublisher, h.store.DeletePublisher}
	case apigen.Institutions:
		return &mutateOps{"institution", h.store.CreateInstitution, h.store.UpdateInstitution, h.store.DeleteInstitution}
	case apigen.Series:
		return &mutateOps{"series", h.store.CreateSeries, h.store.UpdateSeries, h.store.DeleteSeries}
	case apigen.Addresses:
		return &mutateOps{"address", h.store.CreateAddress, h.store.UpdateAddress, h.store.DeleteAddress}
	case apigen.EntryAuthors:
		return &mutateOps{"entry_author", h.store.CreateEntryAuthor, h.store.UpdateEntryAuthor, h.store.DeleteEntryAuthor}
	case apigen.EntryEditors:
		return &mutateOps{"entry_editor", h.store.CreateEntryEditor, h.store.UpdateEntryEditor, h.store.DeleteEntryEditor}
	}
	return nil
}

// dispatchMutate runs the requested write operation. Duplicate-key store
// errors map to 409 Conflict and ErrNotFound to 404; other store errors are
// treated as 400 (typically schema-validation rejections). The writer gate has
// already passed in Mutate by the time this runs.
func (h *Handler) dispatchMutate(w http.ResponseWriter, r *http.Request, req *apigen.MutateRequest) {
	ops := h.mutateOpsFor(req.Resource)
	if ops == nil {
		writeError(w, http.StatusNotImplemented, "resource not implemented yet: "+string(req.Resource))
		return
	}

	switch req.Operation {
	case apigen.Create:
		if req.Data == nil {
			writeError(w, http.StatusBadRequest, "data is required for create")
			return
		}
		id, doc, err := ops.create(r.Context(), *req.Data)
		if err != nil {
			if store.IsDuplicateKey(err) {
				writeError(w, http.StatusConflict, "duplicate key on "+ops.label)
				return
			}
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		dm := map[string]any(doc)
		writeJSON(w, http.StatusOK, apigen.MutateResponse{Id: id, Data: &dm})

	case apigen.Update:
		if req.Id == nil || *req.Id == "" {
			writeError(w, http.StatusBadRequest, "id is required for update")
			return
		}
		if req.Data == nil {
			writeError(w, http.StatusBadRequest, "data is required for update")
			return
		}
		doc, err := ops.update(r.Context(), *req.Id, *req.Data)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, ops.label+" not found")
			return
		}
		if err != nil {
			if store.IsDuplicateKey(err) {
				writeError(w, http.StatusConflict, "duplicate key on "+ops.label)
				return
			}
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		dm := map[string]any(doc)
		writeJSON(w, http.StatusOK, apigen.MutateResponse{Id: *req.Id, Data: &dm})

	case apigen.Delete:
		if req.Id == nil || *req.Id == "" {
			writeError(w, http.StatusBadRequest, "id is required for delete")
			return
		}
		if err := ops.delete(r.Context(), *req.Id); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, ops.label+" not found")
				return
			}
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, apigen.MutateResponse{Id: *req.Id})

	default:
		writeError(w, http.StatusNotImplemented, "operation not implemented yet: "+string(req.Operation))
	}
}
