// Organization email settings: SMTP used for invite emails and tests.
// GET never returns the stored password; PUT keeps it when omitted.
package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/mailer"
	"github.com/stacklab-cs/payloadfox/internal/secrets"
	"github.com/stacklab-cs/payloadfox/internal/tenant"
)

func loadSMTPConfig(r *http.Request, pool *pgxpool.Pool) (mailer.Config, string, error) {
	var raw []byte
	var orgName string
	err := pool.QueryRow(r.Context(), `
		SELECT smtp_config, name FROM organizations WHERE id = $1::uuid
	`, orgID(r)).Scan(&raw, &orgName)
	if err != nil {
		return mailer.Config{}, "", err
	}
	if len(raw) > 0 {
		if dec, derr := secrets.DecryptJSONB(raw, secrets.AADOrgSMTP); derr == nil {
			raw = dec
		}
	}
	var m map[string]any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &m)
	}
	return mailer.FromMap(m), orgName, nil
}

func sanitizedSMTP(c mailer.Config) map[string]any {
	return map[string]any{
		"host": c.Host, "port": c.Port, "encryption": c.Encryption,
		"from": c.From, "username": c.Username,
		"has_password": c.Password != "", "configured": c.Configured(),
	}
}

func getEmailSettings(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg, _, err := loadSMTPConfig(r, pool)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not load settings"})
			return
		}
		writeJSON(w, http.StatusOK, sanitizedSMTP(cfg))
	}
}

func putEmailSettings(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<15))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
			return
		}
		var in struct {
			Host          string `json:"host"`
			Port          int    `json:"port"`
			Encryption    string `json:"encryption"`
			From          string `json:"from"`
			Username      string `json:"username"`
			Password      string `json:"password"`
			ClearPassword bool   `json:"clear_password"`
		}
		if err := json.Unmarshal(body, &in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON"})
			return
		}
		existing, _, err := loadSMTPConfig(r, pool)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not load settings"})
			return
		}
		if in.Encryption == "" {
			in.Encryption = "starttls"
		}
		if in.Port == 0 {
			in.Port = 587
		}
		pass := existing.Password
		if in.ClearPassword {
			pass = ""
		} else if in.Password != "" {
			pass = in.Password
		}
		cfg := mailer.Config{
			Host: strings.TrimSpace(in.Host), Port: in.Port,
			Encryption: strings.ToLower(strings.TrimSpace(in.Encryption)),
			From:       strings.TrimSpace(in.From), Username: strings.TrimSpace(in.Username), Password: pass,
		}
		if err := cfg.Validate(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		raw, _ := json.Marshal(map[string]any{
			"host": cfg.Host, "port": cfg.Port, "encryption": cfg.Encryption,
			"from": cfg.From, "username": cfg.Username, "password": cfg.Password,
		})
		enc, eerr := secrets.EncryptJSONB(raw, secrets.AADOrgSMTP)
		if eerr != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "encryption failed"})
			return
		}
		if _, err := pool.Exec(r.Context(), `
			UPDATE organizations SET smtp_config = $2::jsonb, updated_at = now() WHERE id = $1::uuid
		`, orgID(r), enc); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not save settings"})
			return
		}
		writeJSON(w, http.StatusOK, sanitizedSMTP(cfg))
	}
}

func testEmailSettings(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg, orgName, err := loadSMTPConfig(r, pool)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not load settings"})
			return
		}
		if !cfg.Configured() {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "save SMTP settings first"})
			return
		}
		var email string
		if err := pool.QueryRow(r.Context(), `SELECT email FROM users WHERE id = $1::uuid`, tenant.UserID(r.Context())).Scan(&email); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not resolve your email"})
			return
		}
		body := "This is a test email from PayloadFox for " + orgName + ".\n\nIf you received it, invite emails will work."
		if err := mailer.Send(r.Context(), cfg, []string{email}, "PayloadFox SMTP test", body); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent_to": email})
	}
}
