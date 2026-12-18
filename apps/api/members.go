// Organization membership: list members + pending invites, invite by
// email, accept an invite, and remove a member. Invite tokens are shown
// once as a shareable link (no outbound email sending configured yet —
// the "email" destination connector exists for delivery, not for invites).
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/stacklab-cs/payloadfox/internal/auth"
	"github.com/stacklab-cs/payloadfox/internal/mailer"
	"github.com/stacklab-cs/payloadfox/internal/tenant"
)

var validRoles = map[string]bool{"owner": true, "admin": true, "developer": true, "viewer": true}

func listMembers(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := pool.Query(r.Context(), `
			SELECT u.id::text, u.name, u.email, m.role
			FROM memberships m JOIN users u ON u.id = m.user_id
			WHERE m.organization_id = $1::uuid ORDER BY m.created_at
		`, orgID(r))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		type member struct{ ID, Name, Email, Role string }
		members := []member{}
		for rows.Next() {
			var m member
			if rows.Scan(&m.ID, &m.Name, &m.Email, &m.Role) == nil {
				members = append(members, m)
			}
		}

		inviteRows, err := pool.Query(r.Context(), `
			SELECT id::text, email, role, created_at, expires_at FROM invites
			WHERE organization_id = $1::uuid AND accepted_at IS NULL AND expires_at > now()
			ORDER BY created_at DESC
		`, orgID(r))
		invites := []map[string]any{}
		if err == nil {
			defer inviteRows.Close()
			for inviteRows.Next() {
				var id, email, role string
				var createdAt, expiresAt time.Time
				if inviteRows.Scan(&id, &email, &role, &createdAt, &expiresAt) == nil {
					invites = append(invites, map[string]any{
						"id": id, "email": email, "role": role,
						"created_at": createdAt, "expires_at": expiresAt,
					})
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"members": members, "pending_invites": invites})
	}
}

func createInvite(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Email string `json:"email"`
			Role  string `json:"role"`
		}
		body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
		_ = json.Unmarshal(body, &in)
		in.Email = strings.ToLower(strings.TrimSpace(in.Email))
		if in.Email == "" || !validRoles[in.Role] {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "email and a valid role are required"})
			return
		}
		raw, hash := auth.NewToken()
		userID := tenant.UserID(r.Context())
		var id string
		err := pool.QueryRow(r.Context(), `
			INSERT INTO invites (organization_id, email, role, token_hash, invited_by, expires_at)
			VALUES ($1::uuid, $2, $3, $4, $5::uuid, now() + interval '7 days')
			ON CONFLICT (organization_id, email) DO UPDATE
				SET role = EXCLUDED.role, token_hash = EXCLUDED.token_hash,
					invited_by = EXCLUDED.invited_by, expires_at = EXCLUDED.expires_at,
					accepted_at = NULL, created_at = now()
			RETURNING id::text
		`, orgID(r), in.Email, in.Role, hash, userID).Scan(&id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not create invite"})
			return
		}
		base := dashboardBase()
		if base == "" {
			base = publicBase(r)
		}
		inviteURL := base + "/accept-invite?token=" + raw
		emailSent := false
		emailErr := ""
		if cfg, orgName, err := loadSMTPConfig(r, pool); err == nil && cfg.Configured() {
			subject := fmt.Sprintf("You're invited to %s on PayloadFox", orgName)
			body := fmt.Sprintf(
				"You have been invited to join %s on PayloadFox as %s.\n\nAccept the invite (expires in 7 days):\n%s\n\nIf you were not expecting this, you can ignore this email.\n",
				orgName, in.Role, inviteURL,
			)
			if err := mailer.Send(r.Context(), cfg, []string{in.Email}, subject, body); err != nil {
				emailErr = err.Error()
			} else {
				emailSent = true
			}
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"id": id, "email": in.Email, "role": in.Role, "invite_token": raw,
			"invite_url": inviteURL, "email_sent": emailSent, "email_error": emailErr,
		})
	}
}

// acceptInvite is unauthenticated: the token itself is the credential.
// If the email has no account yet, this also creates one.
func acceptInvite(pool *pgxpool.Pool, cookieSecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Token    string `json:"token"`
			Name     string `json:"name"`
			Password string `json:"password"`
		}
		body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
		_ = json.Unmarshal(body, &in)
		if in.Token == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "token required"})
			return
		}

		ctx := r.Context()
		var inviteID, orgID, email, role string
		err := pool.QueryRow(ctx, `
			SELECT id::text, organization_id::text, email, role FROM invites
			WHERE token_hash = $1 AND accepted_at IS NULL AND expires_at > now()
		`, auth.HashSecret(in.Token)).Scan(&inviteID, &orgID, &email, &role)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "invite not found or expired"})
			return
		}

		var userID, existingHash string
		err = pool.QueryRow(ctx, `SELECT id::text, COALESCE(password_hash,'') FROM users WHERE email = $1`, email).
			Scan(&userID, &existingHash)
		if err == nil {
			// Existing account: joining the org requires proving ownership of
			// it — the account's own password — never the invite token alone.
			if existingHash == "" || bcrypt.CompareHashAndPassword([]byte(existingHash), []byte(in.Password)) != nil {
				writeJSON(w, http.StatusUnauthorized, map[string]any{
					"error": "an account with this email already exists; provide its password to accept the invite",
				})
				return
			}
		} else {
			if in.Name == "" || len(in.Password) < 8 {
				writeJSON(w, http.StatusBadRequest, map[string]any{
					"error": "no account exists for this invite yet; name and an 8+ character password are required",
				})
				return
			}
			hash, hashErr := bcryptHash(in.Password)
			if hashErr != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not hash password"})
				return
			}
			if err := pool.QueryRow(ctx, `
				INSERT INTO users (email, name, password_hash) VALUES ($1, $2, $3) RETURNING id::text
			`, email, in.Name, hash).Scan(&userID); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not create user"})
				return
			}
		}

		_, err = pool.Exec(ctx, `
			INSERT INTO memberships (organization_id, user_id, role) VALUES ($1::uuid, $2::uuid, $3)
			ON CONFLICT (organization_id, user_id) DO UPDATE SET role = EXCLUDED.role
		`, orgID, userID, role)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not create membership"})
			return
		}
		_, _ = pool.Exec(ctx, `UPDATE invites SET accepted_at = now() WHERE id = $1::uuid`, inviteID)

		if err := createSession(pool, w, r, userID, orgID, cookieSecure); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "joined, but could not start session"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "organization_id": orgID})
	}
}

func revokeMember(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		memberID := r.PathValue("user_id")
		if memberID == tenant.UserID(r.Context()) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cannot remove yourself"})
			return
		}
		_, err := pool.Exec(r.Context(), `
			DELETE FROM memberships WHERE organization_id = $1::uuid AND user_id = $2::uuid
		`, orgID(r), memberID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not remove member"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}
