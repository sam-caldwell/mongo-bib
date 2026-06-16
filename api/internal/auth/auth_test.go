package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFromContextRoundTrip(t *testing.T) {
	if _, ok := FromContext(context.Background()); ok {
		t.Fatalf("empty context should yield no user")
	}
	ctx := WithUser(context.Background(), User{Login: "alice"})
	u, ok := FromContext(ctx)
	if !ok || u.Login != "alice" {
		t.Fatalf("expected alice, got %+v ok=%v", u, ok)
	}
}

// captureNext returns a handler that records the in-context user (if any) into
// the supplied pointer and writes 200 with body "next".
func captureNext(t *testing.T, gotUser **User) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, ok := FromContext(r.Context()); ok {
			cp := u
			*gotUser = &cp
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("next"))
	})
}

func TestMiddlewareModes(t *testing.T) {
	cases := []struct {
		name       string
		authMode   string
		devUser    string
		authWriter string
		path       string
		wantStatus int
		wantLogin  string // empty = no user in ctx
		wantErrMsg string // empty = no error body match
	}{
		{
			name:       "default empty AUTH_MODE behaves as oidc and 401s",
			authMode:   "",
			path:       "/query",
			wantStatus: http.StatusUnauthorized,
			wantErrMsg: "oidc auth not yet implemented",
		},
		{
			name:       "oidc mode 401s",
			authMode:   "oidc",
			path:       "/mutate",
			wantStatus: http.StatusUnauthorized,
			wantErrMsg: "oidc auth not yet implemented",
		},
		{
			name:       "dev mode passes through with DEV_USER",
			authMode:   "dev",
			devUser:    "alice",
			path:       "/query",
			wantStatus: http.StatusOK,
			wantLogin:  "alice",
		},
		{
			name:       "dev mode falls back to AUTHORIZED_WRITER when DEV_USER empty",
			authMode:   "dev",
			authWriter: "bob",
			path:       "/query",
			wantStatus: http.StatusOK,
			wantLogin:  "bob",
		},
		{
			name:       "dev mode falls back to sam-caldwell when both env empty",
			authMode:   "dev",
			path:       "/query",
			wantStatus: http.StatusOK,
			wantLogin:  "sam-caldwell",
		},
		{
			name:       "unknown mode returns 500",
			authMode:   "blammo",
			path:       "/query",
			wantStatus: http.StatusInternalServerError,
			wantErrMsg: "unknown AUTH_MODE: blammo",
		},
		{
			name:       "/auth/ prefix bypasses (oidc mode would otherwise 401)",
			authMode:   "oidc",
			path:       "/auth/callback?code=x&state=y",
			wantStatus: http.StatusOK,
		},
		{
			name:       "/auth/ prefix bypasses in dev mode and does NOT inject user",
			authMode:   "dev",
			devUser:    "alice",
			path:       "/auth/callback",
			wantStatus: http.StatusOK,
			wantLogin:  "", // explicitly: bypass means no user inject
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("AUTH_MODE", tc.authMode)
			t.Setenv("DEV_USER", tc.devUser)
			t.Setenv("AUTHORIZED_WRITER", tc.authWriter)

			var got *User
			h := Middleware(captureNext(t, &got))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))

			if rec.Code != tc.wantStatus {
				t.Fatalf("status: want %d, got %d, body=%s", tc.wantStatus, rec.Code, rec.Body.String())
			}
			if tc.wantErrMsg != "" {
				var body map[string]string
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatalf("decoding error body: %v", err)
				}
				if body["error"] != tc.wantErrMsg {
					t.Fatalf("error: want %q, got %q", tc.wantErrMsg, body["error"])
				}
			}
			if tc.wantLogin == "" {
				if got != nil {
					t.Fatalf("expected no user injected, got %+v", *got)
				}
			} else {
				if got == nil {
					t.Fatalf("expected user with login %q, got nil", tc.wantLogin)
				}
				if got.Login != tc.wantLogin {
					t.Fatalf("login: want %q, got %q", tc.wantLogin, got.Login)
				}
			}
		})
	}
}
