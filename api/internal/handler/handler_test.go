package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	apigen "github.com/sam-caldwell/mongo-bib/api/internal/api"
	"github.com/sam-caldwell/mongo-bib/api/internal/auth"
)

func newHandler() *Handler {
	return New(newFakeStore(), "writer")
}

func postJSON(t *testing.T, h http.HandlerFunc, body string, ctx context.Context) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(body))
	if ctx != nil {
		req = req.WithContext(ctx)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func TestQueryDecodeErrors(t *testing.T) {
	h := newHandler()
	rec := postJSON(t, h.Query, `{not-json`, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: want 400, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "invalid json") {
		t.Fatalf("body: %s", rec.Body.String())
	}
}

func TestQueryUnknownResourceAndOperation(t *testing.T) {
	h := newHandler()

	rec := postJSON(t, h.Query, `{"resource":"nope","operation":"list"}`, nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "unknown resource") {
		t.Fatalf("unknown resource: got %d %s", rec.Code, rec.Body.String())
	}

	rec = postJSON(t, h.Query, `{"resource":"entries","operation":"bogus"}`, nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "unknown operation") {
		t.Fatalf("unknown op: got %d %s", rec.Code, rec.Body.String())
	}
}

func TestMutateAuthnAndAuthz(t *testing.T) {
	h := newHandler()

	rec := postJSON(t, h.Mutate, `{"resource":"entries","operation":"create","data":{"x":1}}`, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth: want 401, got %d %s", rec.Code, rec.Body.String())
	}

	ctx := auth.WithUser(context.Background(), auth.User{Login: "intruder"})
	rec = postJSON(t, h.Mutate, `{"resource":"entries","operation":"create","data":{"x":1}}`, ctx)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("forbidden: want 403, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestMutateDecodeAndValidation(t *testing.T) {
	h := newHandler()
	ctx := auth.WithUser(context.Background(), auth.User{Login: "writer"})

	cases := []struct {
		name string
		body string
		code int
		want string
	}{
		{"invalid json", `{not-json`, http.StatusBadRequest, "invalid json"},
		{"unknown resource", `{"resource":"nope","operation":"create"}`, http.StatusBadRequest, "unknown resource"},
		{"unknown op", `{"resource":"entries","operation":"frob"}`, http.StatusBadRequest, "unknown operation"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := postJSON(t, h.Mutate, tc.body, ctx)
			if rec.Code != tc.code || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("got %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestAuthCallback(t *testing.T) {
	h := newHandler()
	rec := httptest.NewRecorder()
	h.AuthCallback(rec, httptest.NewRequest(http.MethodGet, "/auth/callback?code=x&state=y", nil), apigen.AuthCallbackParams{Code: "x", State: "y"})
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("want 501, got %d", rec.Code)
	}
}

func TestNormalizeNumbers(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want any
	}{
		{"bare whole json.Number", json.Number("42"), int64(42)},
		{"bare float json.Number", json.Number("3.14"), 3.14},
		{"unparseable json.Number falls through to string", json.Number("not-a-number"), "not-a-number"},
		{"string passthrough", "hello", "hello"},
		{"bool passthrough", true, true},
		{"nil passthrough", nil, nil},
		{
			"map recursion",
			map[string]any{"a": json.Number("1"), "b": "x"},
			map[string]any{"a": int64(1), "b": "x"},
		},
		{
			"array recursion",
			[]any{json.Number("1"), json.Number("2.5"), "z"},
			[]any{int64(1), 2.5, "z"},
		},
		{
			"nested",
			map[string]any{"k": []any{map[string]any{"y": json.Number("1984")}}},
			map[string]any{"k": []any{map[string]any{"y": int64(1984)}}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeNumbers(tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("want %#v, got %#v", tc.want, got)
			}
		})
	}
}

func TestQueryNormalizesFilterAndSort(t *testing.T) {
	h := newHandler()
	body := `{
		"resource":"entries",
		"operation":"count",
		"filter":{"year":2020},
		"sort":{"year":-1}
	}`
	rec := postJSON(t, h.Query, body, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestMutateNormalizesData(t *testing.T) {
	h := newHandler()
	ctx := auth.WithUser(context.Background(), auth.User{Login: "writer"})
	fs := h.store.(*fakeStore)
	fs.createID = "abc"
	fs.createDoc = map[string]any{"x": 1}

	body := `{"resource":"entries","operation":"create","data":{"year":1984,"nested":[1,2]}}`
	rec := postJSON(t, h.Mutate, body, ctx)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestPtrHelper(t *testing.T) {
	p := ptr(7)
	if p == nil || *p != 7 {
		t.Fatalf("ptr broken")
	}
}
