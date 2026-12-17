// API key management: create, list, rotate, and revoke bearer keys
// (PRD §5.16, OpenAPI §9.7). Secrets are shown once at creation/rotation
// and stored as SHA-256 hashes; listings never include secret material.
// Keys are org-wide or scoped to one environment. An environment-scoped
// caller key can only manage keys inside its own environment.
package main

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/auth"
	"github.com/stacklab-cs/payloadfox/internal/tenant"
)

// validScopes is the closed vocabulary for key scopes. Enforcement across
// handlers is a later slice; unknown strings are rejected now so stored
// scopes stay meaningful when enforcement lands.
var validScopes = map[string]bool{
	"ingest:write":      true,
	"events:read":       true,
	"deliveries:read":   true,
	"deliveries:replay": true,
	"inventory:write":   true,
	"workflows:write":   true,
	"tunnels:manage":    true,
	"billing:read":      true,
}

func callerEnv(r *http.Request) string {
	return tenant.EnvironmentID(r.Context())
}

// resolveEnvRef maps an environment uuid to one owned by the org.
// Empty ref means an org-wide key (nil environment).
func resolveEnvRef(r *http.Request, pool *pgxpool.Pool, org, ref string) (any, bool) {
	if ref == "" {
		return nil, true
	}
	var id string
	err := pool.QueryRow(r.Context(), `
		SELECT e.id::text FROM environments e
		JOIN projects p ON p.id = e.project_id
		WHERE p.organization_id = $1::uuid AND e.id::text = $2
	`, org, ref).Scan(&id)
	if err != nil {
		return nil, false
	}
	return id, true
}

func createAPIKey(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		org := orgID(r)
		body, ok := readBody(w, r, 1<<16)
		if !ok {
			return
		}
		var in struct {
			Name      string   `json:"name"`
			Env       *string  `json:"environment_id"`
			Scopes    []string `json:"scopes"`
			ExpiresAt *string  `json:"expires_at"`
		}
		if !decodeJSON(w, body, &in) {
			return
		}
		if in.Name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name required"})
			return
		}
		if in.Scopes == nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "scopes required"})
			return
		}
		for _, s := range in.Scopes {
			if !validScopes[s] {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown scope: " + s})
				return
			}
		}
		var expires any
		if in.ExpiresAt != nil {
			t, err := time.Parse(time.RFC3339, *in.ExpiresAt)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "expires_at must be RFC3339"})
				return
			}
			if !t.After(time.Now()) {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "expires_at must be in the future"})
				return
			}
			expires = t
		}
		envRef := ""
		if in.Env != nil {
			envRef = *in.Env
		}
		if callerEnv(r) != "" {
			if envRef != "" && envRef != callerEnv(r) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "cannot manage keys outside your environment"})
				return
			}
			envRef = callerEnv(r)
		}
		envID, good := resolveEnvRef(r, pool, org, envRef)
		if !good {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "environment not found in this organization"})
			return
		}
		secret, err := newToken("pf_")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "key generation failed"})
			return
		}
		prefix := secret
		if len(prefix) > 11 {
			prefix = prefix[:11]
		}
		scopesRaw, _ := json.Marshal(in.Scopes)
		var id string
		err = pool.QueryRow(r.Context(), `
			INSERT INTO api_keys (organization_id, environment_id, name, key_prefix, secret_hash, scopes, expires_at)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::jsonb, $7)
			RETURNING id::text
		`, org, envID, in.Name, prefix, auth.HashSecret(secret), string(scopesRaw), expires).Scan(&id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "create failed"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"id": id, "name": in.Name, "key_prefix": prefix, "secret": secret,
		})
	}
}

func listAPIKeys(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		org := orgID(r)
		q := `SELECT id::text, name, key_prefix, scopes, environment_id::text,
		             expires_at, revoked_at, created_at
		      FROM api_keys WHERE organization_id = $1::uuid`
		var out []map[string]any
		if callerEnv(r) != "" {
			out = queryKeys(r, pool, q+` AND environment_id = $2::uuid ORDER BY created_at DESC LIMIT 100`, org, callerEnv(r))
		} else {
			out = queryKeys(r, pool, q+` ORDER BY created_at DESC LIMIT 100`, org)
		}
		if out == nil {
			out = []map[string]any{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out})
	}
}

func queryKeys(r *http.Request, pool *pgxpool.Pool, q string, args ...any) []map[string]any {
	rows, err := pool.Query(r.Context(), q, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, name, prefix string
		var scopes []byte
		var envID *string
		var expires, revoked, created *time.Time
		if err := rows.Scan(&id, &name, &prefix, &scopes, &envID, &expires, &revoked, &created); err != nil {
			continue
		}
		out = append(out, map[string]any{
			"id": id, "name": name, "key_prefix": prefix,
			"scopes": json.RawMessage(scopes), "environment_id": envID,
			"expires_at": expires, "revoked_at": revoked, "created_at": created,
		})
	}
	return out
}

// keyScope limits key management to the caller's environment when the caller
// key itself is environment-scoped.
func keyScope(r *http.Request) (env string, filter bool) {
	if e := callerEnv(r); e != "" {
		return e, true
	}
	return "", false
}

func rotateAPIKey(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		org, ref := orgID(r), r.PathValue("key_id")
		secret, err := newToken("pf_")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "key generation failed"})
			return
		}
		prefix := secret
		if len(prefix) > 11 {
			prefix = prefix[:11]
		}
		q := `UPDATE api_keys SET secret_hash = $3, key_prefix = $4
		      WHERE id = $1::uuid AND organization_id = $2::uuid AND revoked_at IS NULL`
		args := []any{ref, org, auth.HashSecret(secret), prefix}
		if env, filter := keyScope(r); filter {
			q += ` AND environment_id = $5::uuid`
			args = append(args, env)
		}
		tag, err := pool.Exec(r.Context(), q, args...)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "rotate failed"})
			return
		}
		if tag.RowsAffected() == 0 {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "key not found"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": ref, "key_prefix": prefix, "secret": secret})
	}
}

func revokeAPIKey(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		org, ref := orgID(r), r.PathValue("key_id")
		q := `UPDATE api_keys SET revoked_at = now()
		      WHERE id = $1::uuid AND organization_id = $2::uuid`
		args := []any{ref, org}
		if env, filter := keyScope(r); filter {
			q += ` AND environment_id = $3::uuid`
			args = append(args, env)
		}
		tag, err := pool.Exec(r.Context(), q, args...)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "revoke failed"})
			return
		}
		if tag.RowsAffected() == 0 {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "key not found"})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
