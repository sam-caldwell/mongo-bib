//go:build integration

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/sam-caldwell/mongo-bib/api/internal/store"
)

func mongoURI() string {
	if v := os.Getenv("TEST_MONGODB_URI"); v != "" {
		return v
	}
	return "mongodb://localhost:27017/?directConnection=true"
}

func dbName(t *testing.T) string {
	t.Helper()
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "bibliography_e2e_" + hex.EncodeToString(b[:])
}

// connect+drop helper for e2e. The handler chain doesn't enforce schema, so
// for happy-path coverage we don't actually need the validators. Most happy
// path payloads here target lookup tables (no FK constraints).
func setupHandler(t *testing.T) (http.Handler, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := mongo.Connect(options.Client().ApplyURI(mongoURI()))
	if err != nil {
		t.Skipf("mongo not reachable: %v", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		t.Skipf("mongo ping failed: %v", err)
	}
	name := dbName(t)
	db := client.Database(name)
	h := buildHandler(store.New(db), "writer")
	cleanup := func() {
		ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel2()
		_ = db.Drop(ctx2)
		_ = client.Disconnect(ctx2)
	}
	return h, cleanup
}

func post(t *testing.T, ts *httptest.Server, path, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, ts.URL+path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func get(t *testing.T, ts *httptest.Server, path string) (int, string) {
	t.Helper()
	resp, err := http.Get(ts.URL + path)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestE2EHealthz(t *testing.T) {
	t.Setenv("AUTH_MODE", "dev")
	t.Setenv("DEV_USER", "writer")
	h, cleanup := setupHandler(t)
	defer cleanup()
	ts := httptest.NewServer(h)
	defer ts.Close()

	code, body := get(t, ts, "/healthz")
	if code != http.StatusOK || body != "ok" {
		t.Fatalf("healthz: %d %q", code, body)
	}
}

func TestE2EQueryAndMutate_Dev(t *testing.T) {
	t.Setenv("AUTH_MODE", "dev")
	t.Setenv("DEV_USER", "writer")
	h, cleanup := setupHandler(t)
	defer cleanup()
	ts := httptest.NewServer(h)
	defer ts.Close()

	// Happy: create a journal
	code, body := post(t, ts, "/api/v1/mutate", `{"resource":"journals","operation":"create","data":{"name":"E2E J"}}`)
	if code != http.StatusOK {
		t.Fatalf("mutate create: %d %s", code, body)
	}
	var mres struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &mres); err != nil || mres.ID == "" {
		t.Fatalf("mutate response: %v %s", err, body)
	}

	// Happy: list journals
	code, body = post(t, ts, "/api/v1/query", `{"resource":"journals","operation":"list"}`)
	if code != http.StatusOK || !strings.Contains(body, "E2E J") {
		t.Fatalf("list journals: %d %s", code, body)
	}

	// Happy: get journal by id
	code, body = post(t, ts, "/api/v1/query", `{"resource":"journals","operation":"get","id":"`+mres.ID+`"}`)
	if code != http.StatusOK {
		t.Fatalf("get journal: %d %s", code, body)
	}

	// Happy: count
	code, body = post(t, ts, "/api/v1/query", `{"resource":"journals","operation":"count"}`)
	if code != http.StatusOK {
		t.Fatalf("count: %d %s", code, body)
	}

	// Sad: invalid JSON
	code, _ = post(t, ts, "/api/v1/query", `{not-json`)
	if code != http.StatusBadRequest {
		t.Fatalf("invalid json: %d", code)
	}
	// Sad: unknown resource
	code, _ = post(t, ts, "/api/v1/query", `{"resource":"nope","operation":"list"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("unknown res: %d", code)
	}
	// Sad: unknown operation
	code, _ = post(t, ts, "/api/v1/query", `{"resource":"journals","operation":"bogus"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("unknown op: %d", code)
	}
	// Sad: get missing id
	code, _ = post(t, ts, "/api/v1/query", `{"resource":"journals","operation":"get"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("missing id: %d", code)
	}

	// Update + Delete + missing-id mutate sad paths
	code, _ = post(t, ts, "/api/v1/mutate", `{"resource":"journals","operation":"update","id":"`+mres.ID+`","data":{"name":"E2E J updated"}}`)
	if code != http.StatusOK {
		t.Fatalf("update: %d", code)
	}
	code, _ = post(t, ts, "/api/v1/mutate", `{"resource":"journals","operation":"update"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("update missing id: %d", code)
	}
	code, _ = post(t, ts, "/api/v1/mutate", `{"resource":"journals","operation":"create"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("create missing data: %d", code)
	}
	code, _ = post(t, ts, "/api/v1/mutate", `{not-json`)
	if code != http.StatusBadRequest {
		t.Fatalf("mutate invalid json: %d", code)
	}
	code, _ = post(t, ts, "/api/v1/mutate", `{"resource":"journals","operation":"delete","id":"`+mres.ID+`"}`)
	if code != http.StatusOK {
		t.Fatalf("delete: %d", code)
	}
	code, _ = post(t, ts, "/api/v1/mutate", `{"resource":"journals","operation":"delete"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("delete missing id: %d", code)
	}
}

// The middleware closure-captures env at middleware-construction time, so to
// flip AUTH_MODE per case we rebuild the chain inside each subtest.
func TestE2EOIDCMutate401(t *testing.T) {
	t.Setenv("AUTH_MODE", "oidc")
	t.Setenv("DEV_USER", "")
	t.Setenv("AUTHORIZED_WRITER", "")
	h, cleanup := setupHandler(t)
	defer cleanup()
	ts := httptest.NewServer(h)
	defer ts.Close()

	code, _ := post(t, ts, "/api/v1/mutate", `{"resource":"journals","operation":"create","data":{"name":"x"}}`)
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 in oidc mode, got %d", code)
	}
	code, _ = post(t, ts, "/api/v1/query", `{"resource":"journals","operation":"list"}`)
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on query in oidc mode, got %d", code)
	}
}

func TestE2EDevNonWriter403(t *testing.T) {
	t.Setenv("AUTH_MODE", "dev")
	t.Setenv("DEV_USER", "intruder")
	t.Setenv("AUTHORIZED_WRITER", "writer")
	h, cleanup := setupHandler(t)
	defer cleanup()
	ts := httptest.NewServer(h)
	defer ts.Close()

	code, body := post(t, ts, "/api/v1/mutate", `{"resource":"journals","operation":"create","data":{"name":"x"}}`)
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-writer, got %d %s", code, body)
	}
}

func TestE2EAuthCallbackBypass(t *testing.T) {
	t.Setenv("AUTH_MODE", "oidc")
	h, cleanup := setupHandler(t)
	defer cleanup()
	ts := httptest.NewServer(h)
	defer ts.Close()

	code, body := get(t, ts, "/api/v1/auth/callback?code=x&state=y")
	if code != http.StatusNotImplemented {
		t.Fatalf("expected 501 on auth/callback, got %d %s", code, body)
	}
}

func TestE2EUnknownAuthMode500(t *testing.T) {
	t.Setenv("AUTH_MODE", "wat")
	h, cleanup := setupHandler(t)
	defer cleanup()
	ts := httptest.NewServer(h)
	defer ts.Close()
	code, _ := post(t, ts, "/api/v1/query", `{"resource":"journals","operation":"list"}`)
	if code != http.StatusInternalServerError {
		t.Fatalf("expected 500 for unknown auth mode, got %d", code)
	}
}

func TestE2ELoadConfigDefaults(t *testing.T) {
	t.Setenv("MONGODB_URI", "")
	t.Setenv("DB_NAME", "")
	t.Setenv("PORT", "")
	t.Setenv("AUTHORIZED_WRITER", "")
	cfg := loadConfig()
	if cfg.uri == "" || cfg.dbName == "" || cfg.addr == "" || cfg.authorizedWriter == "" {
		t.Fatalf("defaults missing: %+v", cfg)
	}
	if cfg.dbName != "bibliography" || cfg.authorizedWriter != "sam-caldwell" || cfg.addr != ":8080" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestE2ELoadConfigOverrides(t *testing.T) {
	t.Setenv("MONGODB_URI", "mongodb://x")
	t.Setenv("DB_NAME", "mybib")
	t.Setenv("PORT", "9999")
	t.Setenv("AUTHORIZED_WRITER", "me")
	cfg := loadConfig()
	if cfg.uri != "mongodb://x" || cfg.dbName != "mybib" || cfg.addr != ":9999" || cfg.authorizedWriter != "me" {
		t.Fatalf("overrides not applied: %+v", cfg)
	}
}

func TestE2ERunConnectsAndShutsDown(t *testing.T) {
	// Use ephemeral port (:0). run() blocks until ctx is done; we cancel almost
	// immediately to exercise the shutdown path without binding 8080.
	cfg := config{
		uri:              mongoURI(),
		dbName:           dbName(t),
		addr:             "127.0.0.1:0",
		authorizedWriter: "writer",
	}
	t.Setenv("AUTH_MODE", "dev")
	t.Setenv("DEV_USER", "writer")

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, cfg) }()
	time.Sleep(150 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("run did not return after cancel")
	}

	// Cleanup test db
	client, err := mongo.Connect(options.Client().ApplyURI(cfg.uri))
	if err == nil {
		_ = client.Database(cfg.dbName).Drop(context.Background())
		_ = client.Disconnect(context.Background())
	}
}

func TestE2ERunBadURI(t *testing.T) {
	cfg := config{
		uri:              "mongodb://127.0.0.1:1?serverSelectionTimeoutMS=200&connectTimeoutMS=200",
		dbName:           "x",
		addr:             "127.0.0.1:0",
		authorizedWriter: "w",
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := run(ctx, cfg); err == nil {
		t.Fatalf("expected ping error against unreachable mongo")
	}
}

func TestE2EBuildHandlerHealthz(t *testing.T) {
	// buildHandler is callable with a nil-ish store as long as we never invoke
	// store methods. Hit /healthz which doesn't touch the store.
	h := buildHandler(store.New(nil), "writer")
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("healthz: %d %s", rec.Code, rec.Body.String())
	}
}
