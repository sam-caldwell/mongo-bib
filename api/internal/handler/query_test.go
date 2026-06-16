package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apigen "github.com/sam-caldwell/mongo-bib/api/internal/api"
)

func TestQueryOpsForCoverage(t *testing.T) {
	h := newHandler()
	for _, r := range []apigen.Resource{
		apigen.Entries, apigen.People, apigen.Journals, apigen.Publishers,
		apigen.Institutions, apigen.Series, apigen.Addresses,
		apigen.EntryAuthors, apigen.EntryEditors,
	} {
		t.Run(string(r), func(t *testing.T) {
			ops := h.queryOpsFor(r)
			if ops == nil || ops.list == nil || ops.get == nil || ops.count == nil || ops.label == "" {
				t.Fatalf("missing ops for %s: %+v", r, ops)
			}
		})
	}
	if got := h.queryOpsFor(apigen.Resource("nonexistent")); got != nil {
		t.Fatalf("expected nil ops for unknown resource, got %+v", got)
	}
}

func TestQueryDispatchListHappyAndSad(t *testing.T) {
	h := newHandler()
	fs := h.store.(*fakeStore)
	fs.listDocs = []map[string]any{{"_id": "1"}, {"_id": "2"}}
	fs.listTotal = 2

	rec := postJSON(t, h.Query, `{"resource":"entries","operation":"list","page":2,"page_size":25}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("happy list: got %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"total":2`) {
		t.Fatalf("total missing: %s", rec.Body.String())
	}

	rec = postJSON(t, h.Query, `{"resource":"entries","operation":"list"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("default paging list: %d %s", rec.Code, rec.Body.String())
	}

	fs.listErr = errors.New("boom")
	rec = postJSON(t, h.Query, `{"resource":"entries","operation":"list"}`, nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("list error: want 500 got %d", rec.Code)
	}
}

func TestQueryDispatchGet(t *testing.T) {
	h := newHandler()
	fs := h.store.(*fakeStore)

	rec := postJSON(t, h.Query, `{"resource":"entries","operation":"get"}`, nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "id is required") {
		t.Fatalf("missing id: %d %s", rec.Code, rec.Body.String())
	}

	rec = postJSON(t, h.Query, `{"resource":"entries","operation":"get","id":""}`, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty id: %d", rec.Code)
	}

	fs.getErr = errNotFound
	rec = postJSON(t, h.Query, `{"resource":"entries","operation":"get","id":"abc"}`, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("not found: %d %s", rec.Code, rec.Body.String())
	}

	fs.getErr = errors.New("storage gone")
	rec = postJSON(t, h.Query, `{"resource":"entries","operation":"get","id":"abc"}`, nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("get error: %d", rec.Code)
	}

	fs.getErr = nil
	fs.getDoc = map[string]any{"_id": "x", "title": "y"}
	rec = postJSON(t, h.Query, `{"resource":"entries","operation":"get","id":"abc"}`, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"title":"y"`) {
		t.Fatalf("get happy: %d %s", rec.Code, rec.Body.String())
	}
}

func TestQueryDispatchCount(t *testing.T) {
	h := newHandler()
	fs := h.store.(*fakeStore)

	fs.countTotal = 7
	rec := postJSON(t, h.Query, `{"resource":"entries","operation":"count","filter":{"year":2020}}`, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":7`) {
		t.Fatalf("count happy: %d %s", rec.Code, rec.Body.String())
	}

	fs.countErr = errors.New("boom")
	rec = postJSON(t, h.Query, `{"resource":"entries","operation":"count"}`, nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("count error: %d", rec.Code)
	}
}

func TestQueryDispatchSearch(t *testing.T) {
	h := newHandler()
	fs := h.store.(*fakeStore)

	// Missing / blank term → 400.
	rec := postJSON(t, h.Query, `{"resource":"entries","operation":"search"}`, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing term: want 400 got %d %s", rec.Code, rec.Body.String())
	}
	rec = postJSON(t, h.Query, `{"resource":"entries","operation":"search","search":"   "}`, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("blank term: want 400 got %d", rec.Code)
	}

	// Search is entries-only for now → 501 elsewhere.
	rec = postJSON(t, h.Query, `{"resource":"journals","operation":"search","search":"x"}`, nil)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("search non-entries: want 501 got %d", rec.Code)
	}

	// Happy path → 200, delegates to SearchEntries.
	fs.searchDocs = []map[string]any{{"_id": "1", "title": "blockchain"}}
	fs.searchTotal = 1
	rec = postJSON(t, h.Query, `{"resource":"entries","operation":"search","search":"blockchain","page":1,"page_size":10}`, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Fatalf("search happy: %d %s", rec.Code, rec.Body.String())
	}
	if fs.calls["SearchEntries"] != 1 {
		t.Fatalf("SearchEntries calls=%d want 1", fs.calls["SearchEntries"])
	}

	// Store error → 500.
	fs.searchErr = errors.New("boom")
	rec = postJSON(t, h.Query, `{"resource":"entries","operation":"search","search":"x"}`, nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("search error: want 500 got %d", rec.Code)
	}
}

// Exercise dispatchQuery directly with an invalid resource. The public Query
// handler short-circuits on Resource.Valid() so the dispatcher's
// queryOpsFor()==nil branch is otherwise unreachable.
func TestQueryDispatchUnknownResource(t *testing.T) {
	h := newHandler()
	req := apigen.QueryRequest{Resource: apigen.Resource("ghost"), Operation: apigen.List}
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/", nil).WithContext(context.Background())
	h.dispatchQuery(rec, r, &req)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("want 501, got %d", rec.Code)
	}
}
