// Package auth provides Bearer API-key authentication for management APIs,
// plus cookie-based session authentication for the dashboard.
// Secrets/tokens are stored as SHA-256 hashes (shown once at creation).
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/tenant"
)

// SessionCookie is the name of the dashboard session cookie.
const SessionCookie = "pf_session"

// EnvironmentHeader lets a session-authenticated (human) request pick which
// environment it is operating on; Bearer API keys get their environment
// from the key's own scope instead.
const EnvironmentHeader = "X-PayloadFox-Environment"

// HashSecret returns the hex SHA-256 of a raw API secret or session token.
func HashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// NewToken returns a random 32-byte hex token suitable for a session or
// invite, plus its stored hash.
func NewToken() (raw, hash string) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	raw = hex.EncodeToString(buf)
	return raw, HashSecret(raw)
}

// Middleware enforces a valid Bearer API key OR a dashboard session cookie,
// and injects tenant scope. API keys are scoped to an organization and
// optionally one environment; sessions carry an organization and, when the
// caller sends EnvironmentHeader, an environment within it.
func Middleware(pool *pgxpool.Pool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && raw != "" {
			var orgID, envID string
			err := pool.QueryRow(r.Context(), `
				SELECT organization_id::text, COALESCE(environment_id::text,'')
				FROM api_keys
				WHERE secret_hash = $1 AND revoked_at IS NULL
				  AND (expires_at IS NULL OR expires_at > now())
			`, HashSecret(raw)).Scan(&orgID, &envID)
			if err != nil {
				http.Error(w, `{"error":"invalid api key"}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r.WithContext(tenant.WithScope(r.Context(), orgID, envID)))
			return
		}

		cookie, err := r.Cookie(SessionCookie)
		if err != nil || cookie.Value == "" {
			http.Error(w, `{"error":"missing bearer token or session"}`, http.StatusUnauthorized)
			return
		}
		var userID, orgID string
		err = pool.QueryRow(r.Context(), `
			SELECT user_id::text, organization_id::text FROM sessions
			WHERE token_hash = $1 AND expires_at > now()
		`, HashSecret(cookie.Value)).Scan(&userID, &orgID)
		if err != nil {
			http.Error(w, `{"error":"invalid or expired session"}`, http.StatusUnauthorized)
			return
		}
		envID := ""
		if want := r.Header.Get(EnvironmentHeader); want != "" {
			err := pool.QueryRow(r.Context(), `
				SELECT e.id::text FROM environments e
				JOIN projects p ON p.id = e.project_id
				WHERE e.id = $1::uuid AND p.organization_id = $2::uuid
			`, want, orgID).Scan(&envID)
			if err != nil {
				http.Error(w, `{"error":"environment not found in organization"}`, http.StatusForbidden)
				return
			}
		}
		ctx := tenant.WithUser(tenant.WithScope(r.Context(), orgID, envID), userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireEnv rejects requests whose key is not scoped to a single environment.
func RequireEnv(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tenant.EnvironmentID(r.Context()) == "" {
			http.Error(w, `{"error":"key not scoped to an environment"}`, http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
