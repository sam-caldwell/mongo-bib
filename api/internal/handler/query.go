package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	apigen "github.com/sam-caldwell/mongo-bib/api/internal/api"
	"github.com/sam-caldwell/mongo-bib/api/internal/store"
)

// queryOps bundles the read-side store methods for a single resource so the
// dispatcher can run list/get/count uniformly. Per-resource store methods stay
// explicit (validators differ); this just collapses the handler-side switch.
type queryOps struct {
	label string
	list  func(ctx context.Context, page, pageSize int) ([]map[string]any, int64, error)
	get   func(ctx context.Context, id string) (map[string]any, error)
	count func(ctx context.Context, filter map[string]any) (int64, error)
}

// queryOpsFor maps a resource to its read-side store methods, or returns nil
// for an unknown resource (caller responds 501).
func (h *Handler) queryOpsFor(res apigen.Resource) *queryOps {
	switch res {
	case apigen.Entries:
		return &queryOps{"entry", h.store.ListEntries, h.store.GetEntry, h.store.CountEntries}
	case apigen.People:
		return &queryOps{"person", h.store.ListPeople, h.store.GetPerson, h.store.CountPeople}
	case apigen.Journals:
		return &queryOps{"journal", h.store.ListJournals, h.store.GetJournal, h.store.CountJournals}
	case apigen.Publishers:
		return &queryOps{"publisher", h.store.ListPublishers, h.store.GetPublisher, h.store.CountPublishers}
	case apigen.Institutions:
		return &queryOps{"institution", h.store.ListInstitutions, h.store.GetInstitution, h.store.CountInstitutions}
	case apigen.Series:
		return &queryOps{"series", h.store.ListSeries, h.store.GetSeries, h.store.CountSeries}
	case apigen.Addresses:
		return &queryOps{"address", h.store.ListAddresses, h.store.GetAddress, h.store.CountAddresses}
	case apigen.EntryAuthors:
		return &queryOps{"entry_author", h.store.ListEntryAuthors, h.store.GetEntryAuthor, h.store.CountEntryAuthors}
	case apigen.EntryEditors:
		return &queryOps{"entry_editor", h.store.ListEntryEditors, h.store.GetEntryEditor, h.store.CountEntryEditors}
	}
	return nil
}

// dispatchQuery runs the requested read operation. list/search default to
// page 1, pageSize 50 when unset or non-positive; search is currently
// entries-only. Resource/operation have already been enum-validated by Query.
func (h *Handler) dispatchQuery(w http.ResponseWriter, r *http.Request, req *apigen.QueryRequest) {
	ops := h.queryOpsFor(req.Resource)
	if ops == nil {
		writeError(w, http.StatusNotImplemented, "resource not implemented yet: "+string(req.Resource))
		return
	}

	switch req.Operation {
	case apigen.List:
		page := 1
		if req.Page != nil && *req.Page > 0 {
			page = *req.Page
		}
		pageSize := 50
		if req.PageSize != nil && *req.PageSize > 0 {
			pageSize = *req.PageSize
		}
		items, total, err := ops.list(r.Context(), page, pageSize)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		totalInt := int(total)
		writeJSON(w, http.StatusOK, apigen.QueryResponse{
			Data:     items,
			Total:    &totalInt,
			Page:     &page,
			PageSize: &pageSize,
		})

	case apigen.Get:
		if req.Id == nil || *req.Id == "" {
			writeError(w, http.StatusBadRequest, "id is required for get")
			return
		}
		doc, err := ops.get(r.Context(), *req.Id)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, ops.label+" not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, apigen.QueryResponse{Data: []map[string]any{doc}, Total: ptr(1)})

	case apigen.Count:
		var filter map[string]any
		if req.Filter != nil {
			filter = *req.Filter
		}
		total, err := ops.count(r.Context(), filter)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		totalInt := int(total)
		writeJSON(w, http.StatusOK, apigen.QueryResponse{Data: []map[string]any{}, Total: &totalInt})

	case apigen.Search:
		if req.Resource != apigen.Entries {
			writeError(w, http.StatusNotImplemented, "search not implemented for resource: "+string(req.Resource))
			return
		}
		if req.Search == nil || strings.TrimSpace(*req.Search) == "" {
			writeError(w, http.StatusBadRequest, "search term is required for search")
			return
		}
		page := 1
		if req.Page != nil && *req.Page > 0 {
			page = *req.Page
		}
		pageSize := 50
		if req.PageSize != nil && *req.PageSize > 0 {
			pageSize = *req.PageSize
		}
		items, total, err := h.store.SearchEntries(r.Context(), strings.TrimSpace(*req.Search), page, pageSize)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		totalInt := int(total)
		writeJSON(w, http.StatusOK, apigen.QueryResponse{
			Data:     items,
			Total:    &totalInt,
			Page:     &page,
			PageSize: &pageSize,
		})

	default:
		writeError(w, http.StatusNotImplemented, "operation not implemented yet: "+string(req.Operation))
	}
}
