// Package auth provides the HTTP authentication middleware and the typed
// helpers for carrying the authenticated User through the request context.
// The actual writer-authorization check lives in the handler package; this
// package only establishes *who* the caller is.
package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
)

// ctxKey is an unexported context-key type so the stored User can't collide
// with values keyed by other packages.
type ctxKey struct{}

// User is the authenticated caller. Login is the GitHub username, which the
// handler compares against the authorized writer to gate mutations.
type User struct {
	Login string `json:"login"`
}

// FromContext returns the User attached by the middleware, and false if the
// request was never authenticated (e.g. an /auth/ bypass route).
func FromContext(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(ctxKey{}).(User)
	return u, ok
}

// WithUser returns a child context carrying u, for handlers to retrieve via
// FromContext.
func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

// Middleware enforces authentication on protected routes.
//
// AUTH_MODE controls behavior:
//   - "oidc" (default): real GitHub OIDC bearer-token validation. Not yet implemented.
//   - "dev":            no validation; injects DEV_USER (or AUTHORIZED_WRITER if unset)
//     into request context. Local dev only.
//
// The default is intentionally "oidc" so production can't silently allow anonymous
// writes if the operator forgets to set AUTH_MODE.
//
// Paths under /auth/ bypass the middleware (they're the entry points to *establish*
// auth, not protected by it).
func Middleware(next http.Handler) http.Handler {
	// AUTH_MODE/DEV_USER are read once at construction time and closed over, so
	// tests that flip these env vars must rebuild the middleware to take effect.
	mode := strings.ToLower(os.Getenv("AUTH_MODE"))
	if mode == "" {
		mode = "oidc"
	}

	devLogin := os.Getenv("DEV_USER")
	if devLogin == "" {
		devLogin = os.Getenv("AUTHORIZED_WRITER")
	}
	if devLogin == "" {
		devLogin = "sam-caldwell"
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/auth/") {
			next.ServeHTTP(w, r)
			return
		}

		switch mode {
		case "dev":
			ctx := WithUser(r.Context(), User{Login: devLogin})
			next.ServeHTTP(w, r.WithContext(ctx))
		case "oidc":
			writeErr(w, http.StatusUnauthorized, "oidc auth not yet implemented")
		default:
			writeErr(w, http.StatusInternalServerError, "unknown AUTH_MODE: "+mode)
		}
	})
}

// writeErr emits a JSON {"error": msg} body with the given status. Kept local
// so the middleware's error shape matches the handler's without importing it.
func writeErr(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
