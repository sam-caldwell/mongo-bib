// Auth seam. Local dev runs the API with AUTH_MODE=dev, treating every request
// as the authorized writer. A real GitHub OIDC flow (GET /api/v1/auth/callback)
// will replace this stub later: it would read a session/token and derive the
// user + write permission from it.
/** Current viewer and whether they may mutate (only `sam-caldwell` writes). */
export interface AuthState {
  user: string;
  canWrite: boolean;
}

/**
 * Returns the current {@link AuthState}. Stubbed to the authorized writer for
 * dev; the real OIDC-backed implementation will land here later. Views gate
 * write affordances on `canWrite`, but the server is the source of truth.
 */
export function useAuth(): AuthState {
  return { user: "sam-caldwell", canWrite: true };
}
