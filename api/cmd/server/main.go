// Command server is the mongo-bib HTTP API entrypoint. It connects to Mongo,
// mounts the oapi-codegen-generated routes behind the auth middleware at
// /api/v1, exposes /healthz, and shuts down cleanly on SIGINT/SIGTERM. All
// runtime configuration comes from environment variables (see loadConfig).
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	apigen "github.com/sam-caldwell/mongo-bib/api/internal/api"
	"github.com/sam-caldwell/mongo-bib/api/internal/auth"
	"github.com/sam-caldwell/mongo-bib/api/internal/handler"
	"github.com/sam-caldwell/mongo-bib/api/internal/store"
)

// config holds resolved runtime settings. Populated solely from the
// environment so the same binary runs unchanged across local/compose/prod.
type config struct {
	uri              string
	dbName           string
	addr             string
	authorizedWriter string
}

// loadConfig reads configuration from the environment, falling back to
// local-dev-friendly defaults (directConnection Mongo, port 8080, sam-caldwell
// as the lone writer) when a variable is unset.
func loadConfig() config {
	return config{
		uri:              envOr("MONGODB_URI", "mongodb://localhost:27017/?directConnection=true"),
		dbName:           envOr("DB_NAME", "bibliography"),
		addr:             ":" + envOr("PORT", "8080"),
		authorizedWriter: envOr("AUTHORIZED_WRITER", "sam-caldwell"),
	}
}

// buildHandler wires the apigen server interface, auth middleware and /healthz
// into a single root mux. Kept separate from main() so e2e tests can boot the
// same handler chain via httptest.NewServer.
func buildHandler(s *store.Store, authorizedWriter string) http.Handler {
	h := handler.New(s, authorizedWriter)

	apiMux := http.NewServeMux()
	apigen.HandlerFromMuxWithBaseURL(h, apiMux, "")

	root := http.NewServeMux()
	root.Handle("/api/v1/", http.StripPrefix("/api/v1", auth.Middleware(apiMux)))
	root.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	return root
}

// run connects to Mongo (failing fast if the initial Ping doesn't succeed),
// starts the HTTP server, and blocks until ctx is cancelled or the server
// errors. On shutdown it drains in-flight requests and disconnects the client
// within bounded timeouts. Returns nil on a clean signal-driven shutdown.
func run(ctx context.Context, cfg config) error {
	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(options.Client().ApplyURI(cfg.uri))
	if err != nil {
		return err
	}
	if err := client.Ping(connectCtx, nil); err != nil {
		return err
	}
	log.Printf("mongo connected: %s/%s", cfg.uri, cfg.dbName)

	root := buildHandler(store.New(client.Database(cfg.dbName)), cfg.authorizedWriter)

	mode := os.Getenv("AUTH_MODE")
	if mode == "" {
		mode = "oidc (default)"
	}
	log.Printf("auth mode: %s; authorized writer: %s", mode, cfg.authorizedWriter)

	srv := &http.Server{
		Addr:              cfg.addr,
		Handler:           root,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("listening on %s", cfg.addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		_ = client.Disconnect(context.Background())
		return err
	}
	log.Printf("shutdown signal received")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
	_ = client.Disconnect(shutdownCtx)
	return nil
}

// main wires a signal-cancelled context to run and exits non-zero on failure.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, loadConfig()); err != nil {
		log.Fatalf("server: %v", err)
	}
}

// envOr returns the value of environment variable k, or d when it is unset or
// empty (empty is treated as unset so a blank override never wins).
func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
