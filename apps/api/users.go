// Human-user auth for the dashboard: signup (bootstraps an org, a default
// project + environment, and an owner membership), login, logout, session
// introspection, and org switching. Separate from the Bearer API-key auth
// used by SDKs/ingestion — see internal/auth.Middleware for both paths.
package main

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/stacklab-cs/payloadfox/internal/auth"
	"github.com/stacklab-cs/payloadfox/internal/tenant"
)

const sessionTTL = 30 * 24 * time.Hour

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func bcryptHash(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = slugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		s = "org"
	}
	return s
}

func setSessionCookie(w http.ResponseWriter, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
}

func createSession(pool *pgxpool.Pool, w http.ResponseWriter, r *http.Request, userID, orgID string, secure bool) error {
	raw, hash := auth.NewToken()
	_, err := pool.Exec(r.Context(), `
		INSERT INTO sessions (user_id, organization_id, token_hash, expires_at)
		VALUES ($1::uuid, $2::uuid, $3, now() + interval '30 days')
	`, userID, orgID, hash)
	if err != nil {
		return err
	}
	setSessionCookie(w, raw, secure)
	return nil
}

// signup creates a user, an organization (if the email's domain/org name is
// new), a default project + "production" environment, and an owner
// membership, then starts a session. One request, one working account.
func signup(pool *pgxpool.Pool, cookieSecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name     string `json:"name"`
			Email    string `json:"email"`
			Password string `json:"password"`
			OrgName  string `json:"org_name"`
		}
		body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
		_ = json.Unmarshal(body, &in)
		in.Email = strings.ToLower(strings.TrimSpace(in.Email))
		if in.Name == "" || in.Email == "" || len(in.Password) < 8 || in.OrgName == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": "name, email, org_name and a password of at least 8 characters are required",
			})
			return
		}
		hash, err := bcryptHash(in.Password)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not hash password"})
			return
		}

		ctx := r.Context()
		tx, err := pool.Begin(ctx)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not start transaction"})
			return
		}
		defer tx.Rollback(ctx)

		var userID string
		err = tx.QueryRow(ctx, `
			INSERT INTO users (email, name, password_hash) VALUES ($1, $2, $3)
			RETURNING id::text
		`, in.Email, in.Name, hash).Scan(&userID)
		if err != nil {
			if strings.Contains(err.Error(), "users_email_key") {
				writeJSON(w, http.StatusConflict, map[string]any{"error": "an account with that email already exists"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not create user"})
			return
		}

		slug := slugify(in.OrgName)
		var orgID string
		for attempt := 0; attempt < 5; attempt++ {
			candidate := slug
			if attempt > 0 {
				candidate = slug + "-" + auth.HashSecret(slug + time.Now().String())[:6]
			}
			err = tx.QueryRow(ctx, `
				INSERT INTO organizations (name, slug) VALUES ($1, $2)
				RETURNING id::text
			`, in.OrgName, candidate).Scan(&orgID)
			if err == nil {
				break
			}
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not create organization"})
			return
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO memberships (organization_id, user_id, role) VALUES ($1::uuid, $2::uuid, 'owner')
		`, orgID, userID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not create membership"})
			return
		}

		var projectID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO projects (organization_id, name, slug) VALUES ($1::uuid, 'Default', 'default')
			RETURNING id::text
		`, orgID).Scan(&projectID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not create project"})
			return
		}
		var envID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO environments (project_id, name, slug) VALUES ($1::uuid, 'Production', 'production')
			RETURNING id::text
		`, projectID).Scan(&envID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not create environment"})
			return
		}

		if err := tx.Commit(ctx); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not finish signup"})
			return
		}
		if err := createSession(pool, w, r, userID, orgID, cookieSecure); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "account created, but could not start session"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"user_id": userID, "organization_id": orgID, "project_id": projectID, "environment_id": envID,
		})
	}
}

func login(pool *pgxpool.Pool, cookieSecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
		_ = json.Unmarshal(body, &in)
		in.Email = strings.ToLower(strings.TrimSpace(in.Email))

		var userID, hash string
		err := pool.QueryRow(r.Context(), `
			SELECT id::text, COALESCE(password_hash,'') FROM users WHERE email = $1 AND status = 'active'
		`, in.Email).Scan(&userID, &hash)
		if err != nil || hash == "" || bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid email or password"})
			return
		}

		var orgID string
		err = pool.QueryRow(r.Context(), `
			SELECT organization_id::text FROM memberships WHERE user_id = $1::uuid ORDER BY created_at LIMIT 1
		`, userID).Scan(&orgID)
		if err != nil {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "this account has no organization"})
			return
		}
		if err := createSession(pool, w, r, userID, orgID, cookieSecure); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not start session"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"user_id": userID, "organization_id": orgID})
	}
}

func logout(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie(auth.SessionCookie); err == nil {
			_, _ = pool.Exec(r.Context(), `DELETE FROM sessions WHERE token_hash = $1`, auth.HashSecret(cookie.Value))
		}
		http.SetCookie(w, &http.Cookie{Name: auth.SessionCookie, Value: "", Path: "/", MaxAge: -1})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// me returns the current user, their organization memberships (for the org
// switcher), and the active organization.
func me(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := tenant.UserID(r.Context())
		if userID == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "no active session"})
			return
		}
		var email, name string
		if err := pool.QueryRow(r.Context(), `SELECT email, name FROM users WHERE id = $1::uuid`, userID).
			Scan(&email, &name); err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "user not found"})
			return
		}
		rows, err := pool.Query(r.Context(), `
			SELECT o.id::text, o.name, o.slug, m.role
			FROM memberships m JOIN organizations o ON o.id = m.organization_id
			WHERE m.user_id = $1::uuid ORDER BY m.created_at
		`, userID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		type org struct {
			ID, Name, Slug, Role string
		}
		orgs := []org{}
		for rows.Next() {
			var o org
			if rows.Scan(&o.ID, &o.Name, &o.Slug, &o.Role) == nil {
				orgs = append(orgs, o)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"user":                map[string]any{"id": userID, "email": email, "name": name},
			"organizations":       orgs,
			"active_organization": orgID(r),
		})
	}
}

// switchOrg changes which organization this session acts on; the caller
// must already be a member.
func switchOrg(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := tenant.UserID(r.Context())
		var in struct {
			OrganizationID string `json:"organization_id"`
		}
		body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
		_ = json.Unmarshal(body, &in)

		var isMember bool
		err := pool.QueryRow(r.Context(), `
			SELECT EXISTS(SELECT 1 FROM memberships WHERE user_id = $1::uuid AND organization_id = $2::uuid)
		`, userID, in.OrganizationID).Scan(&isMember)
		if err != nil || !isMember {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "not a member of that organization"})
			return
		}
		cookie, err := r.Cookie(auth.SessionCookie)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "no active session"})
			return
		}
		_, err = pool.Exec(r.Context(), `
			UPDATE sessions SET organization_id = $1::uuid WHERE token_hash = $2
		`, in.OrganizationID, auth.HashSecret(cookie.Value))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not switch organization"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "organization_id": in.OrganizationID})
	}
}
