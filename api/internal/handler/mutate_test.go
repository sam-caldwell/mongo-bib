package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apigen "github.com/sam-caldwell/mongo-bib/api/internal/api"
	"github.com/sam-caldwell/mongo-bib/api/internal/auth"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestMutateOpsForCoverage(t *testing.T) {
	h := newHandler()
	for _, r := range []apigen.Resource{
		apigen.Entries, apigen.People, apigen.Journals, apigen.Publishers,
		apigen.Institutions, apigen.Series, apigen.Addresses,
		apigen.EntryAuthors, apigen.EntryEditors,
	} {
		t.Run(string(r), func(t *testing.T) {
			ops := h.mutateOpsFor(r)
			if ops == nil || ops.create == nil || ops.update == nil || ops.delete == nil || ops.label == "" {
				t.Fatalf("missing ops for %s: %+v", r, ops)
			}
		})
	}
	if got := h.mutateOpsFor(apigen.Resource("ghost")); got != nil {
		t.Fatalf("expected nil ops, got %+v", got)
	}
}

func writerCtx() context.Context {
	return auth.WithUser(context.Background(), auth.User{Login: "writer"})
}

// dupKeyErr fabricates an error that store.IsDuplicateKey will recognize.
// The mongo driver exposes IsDuplicateKeyError; the easiest stable way to
// build a positive sample is a WriteException with code 11000.
func dupKeyErr() error {
	return mongo.WriteException{
		WriteErrors: []mongo.WriteError{{Code: 11000, Message: "E11000 duplicate key"}},
	}
}

func TestMutateCreate(t *testing.T) {
	h := newHandler()
	fs := h.store.(*fakeStore)
	ctx := writerCtx()

	// missing data
	rec := postJSON(t, h.Mutate, `{"resource":"entries","operation":"create"}`, ctx)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "data is required") {
		t.Fatalf("missing data: %d %s", rec.Code, rec.Body.String())
	}

	// duplicate-key -> 409
	fs.createErr = dupKeyErr()
	rec = postJSON(t, h.Mutate, `{"resource":"entries","operation":"create","data":{"x":1}}`, ctx)
	if rec.Code != http.StatusConflict {
		t.Fatalf("dup: %d %s", rec.Code, rec.Body.String())
	}

	// other create error -> 400
	fs.createErr = errors.New("validator failed")
	rec = postJSON(t, h.Mutate, `{"resource":"entries","operation":"create","data":{"x":1}}`, ctx)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("create err: %d %s", rec.Code, rec.Body.String())
	}

	// happy
	fs.createErr = nil
	fs.createID = "id1"
	fs.createDoc = map[string]any{"hello": "world"}
	rec = postJSON(t, h.Mutate, `{"resource":"entries","operation":"create","data":{"x":1}}`, ctx)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"id":"id1"`) {
		t.Fatalf("create happy: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMutateUpdate(t *testing.T) {
	h := newHandler()
	fs := h.store.(*fakeStore)
	ctx := writerCtx()

	rec := postJSON(t, h.Mutate, `{"resource":"entries","operation":"update"}`, ctx)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "id is required") {
		t.Fatalf("missing id: %d %s", rec.Code, rec.Body.String())
	}

	rec = postJSON(t, h.Mutate, `{"resource":"entries","operation":"update","id":"x"}`, ctx)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "data is required") {
		t.Fatalf("missing data: %d %s", rec.Code, rec.Body.String())
	}

	fs.updateErr = errNotFound
	rec = postJSON(t, h.Mutate, `{"resource":"entries","operation":"update","id":"x","data":{"y":1}}`, ctx)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("not found: %d", rec.Code)
	}

	fs.updateErr = dupKeyErr()
	rec = postJSON(t, h.Mutate, `{"resource":"entries","operation":"update","id":"x","data":{"y":1}}`, ctx)
	if rec.Code != http.StatusConflict {
		t.Fatalf("dup: %d", rec.Code)
	}

	fs.updateErr = errors.New("oops")
	rec = postJSON(t, h.Mutate, `{"resource":"entries","operation":"update","id":"x","data":{"y":1}}`, ctx)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("other err: %d", rec.Code)
	}

	fs.updateErr = nil
	fs.updateDoc = map[string]any{"y": 1}
	rec = postJSON(t, h.Mutate, `{"resource":"entries","operation":"update","id":"x","data":{"y":1}}`, ctx)
	if rec.Code != http.StatusOK {
		t.Fatalf("happy: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMutateDelete(t *testing.T) {
	h := newHandler()
	fs := h.store.(*fakeStore)
	ctx := writerCtx()

	rec := postJSON(t, h.Mutate, `{"resource":"entries","operation":"delete"}`, ctx)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "id is required") {
		t.Fatalf("missing id: %d %s", rec.Code, rec.Body.String())
	}

	fs.deleteErr = errNotFound
	rec = postJSON(t, h.Mutate, `{"resource":"entries","operation":"delete","id":"x"}`, ctx)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("not found: %d", rec.Code)
	}

	fs.deleteErr = errors.New("io fail")
	rec = postJSON(t, h.Mutate, `{"resource":"entries","operation":"delete","id":"x"}`, ctx)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("other: %d", rec.Code)
	}

	fs.deleteErr = nil
	rec = postJSON(t, h.Mutate, `{"resource":"entries","operation":"delete","id":"x"}`, ctx)
	if rec.Code != http.StatusOK {
		t.Fatalf("happy: %d", rec.Code)
	}
}

// dispatchMutate's unknown-resource branch is unreachable via Mutate() because
// Resource.Valid() blocks it; call dispatcher directly to cover.
func TestMutateDispatchUnknownResource(t *testing.T) {
	h := newHandler()
	req := apigen.MutateRequest{Resource: apigen.Resource("ghost"), Operation: apigen.Create}
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/", nil).WithContext(writerCtx())
	h.dispatchMutate(rec, r, &req)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("want 501, got %d", rec.Code)
	}
}

// dispatchMutate's "operation not implemented" default branch is also
// unreachable through the public surface (Operation.Valid catches everything
// outside create/update/delete). Drive the dispatcher directly with a fake op.
func TestMutateDispatchUnknownOperation(t *testing.T) {
	h := newHandler()
	req := apigen.MutateRequest{
		Resource:  apigen.Entries,
		Operation: apigen.MutateOperation("frob"),
	}
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/", nil).WithContext(writerCtx())
	h.dispatchMutate(rec, r, &req)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("want 501, got %d", rec.Code)
	}
}
