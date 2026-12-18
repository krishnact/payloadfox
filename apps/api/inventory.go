// Inventory management API: source, destination, and route CRUD scoped to
// one environment (PRD §9.2–§9.4). Reads and writes carry tenant context;
// cross-environment access returns 404, never 403 details. Deletes blocked
// by deliveries/routes history fail with 409 instead of 500.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/connector"
	"github.com/stacklab-cs/payloadfox/internal/delivery"
	"github.com/stacklab-cs/payloadfox/internal/secrets"
)

func readBody(w http.ResponseWriter, r *http.Request, max int64) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, max))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
		return nil, false
	}
	return body, true
}

func decodeJSON(w http.ResponseWriter, body []byte, v any) bool {
	if err := json.Unmarshal(body, v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON"})
		return false
	}
	return true
}

func isConflict(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code == "23503" // foreign_key_violation (RESTRICT references)
	}
	return false
}

// jsonObject parses an optional JSON object field; nil stays nil (no change
// on PATCH, '{}' default on create). Non-objects are rejected.
func jsonObject(raw json.RawMessage, allowNil bool) (any, bool) {
	if len(raw) == 0 {
		if allowNil {
			return nil, true
		}
		return map[string]any{}, true
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, false
	}
	if _, ok := v.(map[string]any); !ok {
		return nil, false
	}
	return v, true
}

var validSourceTypes = map[string]bool{
	"webhook": true, "rest": true, "sdk": true, "internal": true,
	"scheduled": true, "db_connector": true, "broker_connector": true,
}

var validStatuses = map[string]bool{
	"enabled": true, "disabled": true,
}

var validDestStatuses = map[string]bool{
	"enabled": true, "disabled": true, "degraded": true, "unreachable": true, "unknown": true,
}

var validMatchModes = map[string]bool{
	"all_matching": true, "first_match": true, "priority_order": true,
}

var validHTTPMethods = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "HEAD": true, "OPTIONS": true,
}

// validDestModes mirrors the routes.destination_mode CHECK. Only the subset
// accepted by delivery.SupportedDestMode is actually executed; the rest are
// rejected explicitly at create/patch (never silently skipped at dispatch).
var validDestModes = map[string]bool{
	"parallel": true, "sequential": true, "load_balanced": true,
}

func normalizeMethods(methods []string) ([]string, bool) {
	out := make([]string, 0, len(methods))
	seen := map[string]bool{}
	for _, m := range methods {
		u := strings.ToUpper(strings.TrimSpace(m))
		if u == "" {
			continue
		}
		if !validHTTPMethods[u] {
			return nil, false
		}
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	return out, true
}

// ---------- sources ----------

func createSource(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, ok := readBody(w, r, 1<<16)
		if !ok {
			return
		}
		var in struct {
			Name           string          `json:"name"`
			SourceType     string          `json:"source_type"`
			Auth           json.RawMessage `json:"auth_config"`
			Signature      json.RawMessage `json:"signature_config"`
			RateLimit      json.RawMessage `json:"rate_limit_config"`
			AllowedMethods []string        `json:"allowed_methods"`
			EndpointKey    string          `json:"endpoint_key"`
			Status         string          `json:"status"`
		}
		if !decodeJSON(w, body, &in) {
			return
		}
		if in.Name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name required"})
			return
		}
		stype := in.SourceType
		if stype == "" {
			stype = "webhook"
		}
		if !validSourceTypes[stype] {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown source_type"})
			return
		}
		status := in.Status
		if status == "" {
			status = "enabled"
		}
		if !validStatuses[status] {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown status"})
			return
		}
		auth, good := jsonObject(in.Auth, false)
		sig, good2 := jsonObject(in.Signature, false)
		rl, good3 := jsonObject(in.RateLimit, false)
		if !good || !good2 || !good3 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "configs must be JSON objects"})
			return
		}
		allowed, ok := normalizeMethods(in.AllowedMethods)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "allowed_methods must contain valid HTTP methods"})
			return
		}
		pub, err := newToken("src_")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "key generation failed"})
			return
		}
		ep := in.EndpointKey
		if ep == "" {
			if ep, err = newToken("src_"); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "key generation failed"})
				return
			}
		}
		encEP, err := secrets.Encrypt([]byte(ep), secrets.AADSourceEndpoint)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "encryption failed"})
			return
		}
		encAuth, err := secrets.EncryptJSONB([]byte(toJSON(auth)), secrets.AADSourceAuth)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "encryption failed"})
			return
		}
		encSig, err := secrets.EncryptJSONB([]byte(toJSON(sig)), secrets.AADSourceSignature)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "encryption failed"})
			return
		}
		var id string
		err = pool.QueryRow(r.Context(), `
			INSERT INTO sources (environment_id, name, public_key, source_type, endpoint_key, endpoint_key_hash,
			                     auth_config, signature_config, rate_limit_config, allowed_methods, status)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7::jsonb, $8::jsonb, $9::jsonb, $10::jsonb, $11)
			RETURNING id::text
		`, envID(r), in.Name, pub, stype, encEP, secrets.KeyHash(ep), encAuth, encSig, toJSON(rl), toJSON(allowed), status).Scan(&id)
		if err != nil {
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == "23505" {
				writeJSON(w, http.StatusConflict, map[string]any{"error": "endpoint_key already in use"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "create failed"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"id": id, "name": in.Name, "public_key": pub, "source_type": stype,
			"endpoint_key": ep, "status": status, "allowed_methods": allowed,
		})
	}
}

func toJSON(v any) string {
	raw, _ := json.Marshal(v)
	if len(raw) == 0 {
		return "{}"
	}
	return string(raw)
}

func getSource(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m, err := fetchSource(r.Context(), pool, envID(r), r.PathValue("source_id"))
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "source not found"})
			return
		}
		writeJSON(w, http.StatusOK, m)
	}
}

type sourceRow struct {
	ID, Name, PublicKey, SourceType, EndpointKey, Status string
	Auth, Sig, RateLimit, AllowedRaw                     []byte
	Allowed                                              []string
}

func fetchSourceRaw(ctx context.Context, pool *pgxpool.Pool, env, ref string) (*sourceRow, error) {
	var id, name, pub, stype, ep, status string
	var auth, sig, rl, allowedRaw []byte
	err := pool.QueryRow(ctx, `
		SELECT id::text, name, public_key, source_type, endpoint_key, status,
		       auth_config, signature_config, rate_limit_config, allowed_methods
		FROM sources WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2)
	`, env, ref).Scan(&id, &name, &pub, &stype, &ep, &status, &auth, &sig, &rl, &allowedRaw)
	if err != nil {
		return nil, err
	}
	epPlain, err := secrets.Decrypt(ep, secrets.AADSourceEndpoint)
	if err != nil {
		return nil, err
	}
	auth, err = secrets.DecryptJSONB(auth, secrets.AADSourceAuth)
	if err != nil {
		return nil, err
	}
	sig, err = secrets.DecryptJSONB(sig, secrets.AADSourceSignature)
	if err != nil {
		return nil, err
	}
	allowed := []string{}
	if len(allowedRaw) > 0 {
		_ = json.Unmarshal(allowedRaw, &allowed)
	}
	return &sourceRow{
		ID: id, Name: name, PublicKey: pub, SourceType: stype, EndpointKey: string(epPlain),
		Status: status, Auth: auth, Sig: sig, RateLimit: rl, AllowedRaw: allowedRaw, Allowed: allowed,
	}, nil
}

// fetchSource returns the API-facing (masked) source detail.
func fetchSource(ctx context.Context, pool *pgxpool.Pool, env, ref string) (map[string]any, error) {
	r, err := fetchSourceRaw(ctx, pool, env, ref)
	if err != nil {
		return nil, err
	}
	sigKeys := map[string]bool{"secret": true, "server_key": true}
	return map[string]any{
		"id": r.ID, "name": r.Name, "public_key": r.PublicKey, "source_type": r.SourceType,
		"endpoint_key": r.EndpointKey, "status": r.Status,
		"auth_config":       maskJSONObject(r.Auth, sourceAuthSecretKeys(), false),
		"signature_config":  maskJSONObject(r.Sig, sigKeys, false),
		"rate_limit_config": json.RawMessage(r.RateLimit),
		"allowed_methods":   r.Allowed,
	}, nil
}

func patchSource(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ref := r.PathValue("source_id")
		body, ok := readBody(w, r, 1<<16)
		if !ok {
			return
		}
		var in struct {
			Name           *string         `json:"name"`
			Status         *string         `json:"status"`
			Auth           json.RawMessage `json:"auth_config"`
			Signature      json.RawMessage `json:"signature_config"`
			RateLimit      json.RawMessage `json:"rate_limit_config"`
			AllowedMethods json.RawMessage `json:"allowed_methods"`
		}
		if !decodeJSON(w, body, &in) {
			return
		}
		sets := []string{}
		args := []any{envID(r), ref}
		ph := func() string { return "$" + strconv.Itoa(len(args)) }
		if in.Name != nil {
			if *in.Name == "" {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name must not be empty"})
				return
			}
			args = append(args, *in.Name)
			sets = append(sets, "name = "+ph())
		}
		if in.Status != nil {
			if !validStatuses[*in.Status] {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown status"})
				return
			}
			args = append(args, *in.Status)
			sets = append(sets, "status = "+ph())
		}
		if len(in.AllowedMethods) > 0 {
			var methods []string
			if err := json.Unmarshal(in.AllowedMethods, &methods); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "allowed_methods must be an array"})
				return
			}
			allowed, ok := normalizeMethods(methods)
			if !ok {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "allowed_methods must contain valid HTTP methods"})
				return
			}
			args = append(args, toJSON(allowed))
			sets = append(sets, "allowed_methods = "+ph()+"::jsonb")
		}
		if len(in.Auth) > 0 || len(in.Signature) > 0 {
			cur, cerr := fetchSourceRaw(r.Context(), pool, envID(r), ref)
			if cerr != nil {
				writeJSON(w, http.StatusNotFound, map[string]any{"error": "source not found"})
				return
			}
			if len(in.Auth) > 0 {
				v, good := jsonObject(in.Auth, true)
				if !good || v == nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": "auth_config must be a JSON object"})
					return
				}
				m, _ := v.(map[string]any)
				typ, _ := m["type"].(string)
				merged, merr := mergeMaskedObject(cur.Auth, []byte(toJSON(v)), sourceAuthSecretKeys(), false, typ != "none")
				if merr != nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid auth_config"})
					return
				}
				enc, eerr := secrets.EncryptJSONB(merged, secrets.AADSourceAuth)
				if eerr != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "encryption failed"})
					return
				}
				args = append(args, enc)
				sets = append(sets, "auth_config = "+ph()+"::jsonb")
			}
			if len(in.Signature) > 0 {
				v, good := jsonObject(in.Signature, true)
				if !good || v == nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": "signature_config must be a JSON object"})
					return
				}
				m, _ := v.(map[string]any)
				typ, _ := m["type"].(string)
				keys := map[string]bool{"secret": true, "server_key": true}
				merged, merr := mergeMaskedObject(cur.Sig, []byte(toJSON(v)), keys, false, typ != "none")
				if merr != nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid signature_config"})
					return
				}
				enc, eerr := secrets.EncryptJSONB(merged, secrets.AADSourceSignature)
				if eerr != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "encryption failed"})
					return
				}
				args = append(args, enc)
				sets = append(sets, "signature_config = "+ph()+"::jsonb")
			}
		}
		if len(in.RateLimit) > 0 {
			v, good := jsonObject(in.RateLimit, true)
			if !good || v == nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "rate_limit_config must be a JSON object"})
				return
			}
			args = append(args, toJSON(v))
			sets = append(sets, "rate_limit_config = "+ph()+"::jsonb")
		}
		if len(sets) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nothing to update"})
			return
		}
		q := `UPDATE sources SET ` + joinSets(sets) + `, updated_at = now()
			WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2)`
		tag, err := pool.Exec(r.Context(), q, args...)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "update failed"})
			return
		}
		if tag.RowsAffected() == 0 {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "source not found"})
			return
		}
		m, err := fetchSource(r.Context(), pool, envID(r), ref)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "source not found"})
			return
		}
		writeJSON(w, http.StatusOK, m)
	}
}

func joinSets(sets []string) string {
	out := ""
	for i, s := range sets {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

func deleteSource(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ref := r.PathValue("source_id")
		tag, err := pool.Exec(r.Context(), `
			DELETE FROM sources WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2)
		`, envID(r), ref)
		if err != nil {
			if isConflict(err) {
				writeJSON(w, http.StatusConflict, map[string]any{"error": "source has routes or history"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "delete failed"})
			return
		}
		if tag.RowsAffected() == 0 {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "source not found"})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// rotateSourceSecret generates a fresh webhook secret, merges it into
// auth_config.secret, and returns it once (never stored in clear elsewhere).
func rotateSourceSecret(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ref := r.PathValue("source_id")
		secret, err := newToken("whsec_")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "key generation failed"})
			return
		}
		cur, cerr := fetchSourceRaw(r.Context(), pool, envID(r), ref)
		if cerr != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "source not found"})
			return
		}
		cfg, _ := decodeObj(cur.Auth)
		cfg["type"] = "secret"
		if h, _ := cfg["header"].(string); h == "" {
			cfg["header"] = "X-Webhook-Secret"
		}
		cfg["secret"] = secret
		merged, _ := json.Marshal(cfg)
		enc, eerr := secrets.EncryptJSONB(merged, secrets.AADSourceAuth)
		if eerr != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "encryption failed"})
			return
		}
		tag, err := pool.Exec(r.Context(), `
			UPDATE sources SET auth_config = $3::jsonb, updated_at = now()
			WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2)
		`, envID(r), ref, enc)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "rotation failed"})
			return
		}
		if tag.RowsAffected() == 0 {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "source not found"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"secret": secret})
	}
}

func quoteJSON(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

// targetSummary returns a credential-free host/endpoint hint for flow views.
func targetSummary(dtype string, raw []byte) string {
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	str := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	cleanURL := func(raw string) string {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return raw
		}
		return u.Host
	}
	switch dtype {
	case "http", "tunnel", "slack", "discord":
		if dtype == "tunnel" {
			return "service:" + str("service")
		}
		if u := str("url", "webhook_url"); u != "" {
			return cleanURL(u)
		}
	case "kafka":
		return str("brokers")
	case "mongodb", "mongo":
		u := str("uri")
		if parsed, err := url.Parse(u); err == nil && parsed.Host != "" {
			return parsed.Host
		}
		return u
	case "postgres":
		return cleanURL(str("conn"))
	case "mysql":
		if u := str("dsn"); u != "" {
			if at := strings.LastIndex(u, "@"); at >= 0 {
				u = u[at+1:]
			}
			if slash := strings.Index(u, "/"); slash >= 0 {
				u = u[:slash]
			}
			return u
		}
	case "redis", "nats", "rabbitmq", "mqtt", "email", "s3", "minio", "sqs", "pubsub":
		switch dtype {
		case "redis", "nats", "mqtt":
			return str("addr", "url")
		case "rabbitmq":
			return str("url")
		case "email":
			h := str("host")
			if p := str("port"); p != "" {
				return h + ":" + p
			}
			return h
		case "s3", "minio":
			return str("bucket", "endpoint")
		case "sqs":
			return cleanURL(str("queue_url"))
		case "pubsub":
			return str("project")
		}
	}
	return ""
}

// ---------- destinations ----------

func createDestination(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, ok := readBody(w, r, 1<<16)
		if !ok {
			return
		}
		var in struct {
			Name      string          `json:"name"`
			DestType  string          `json:"destination_type"`
			Target    json.RawMessage `json:"target_config"`
			Auth      json.RawMessage `json:"auth_config"`
			Headers   json.RawMessage `json:"headers"`
			Retry     json.RawMessage `json:"retry_policy"`
			TimeoutMs *int            `json:"timeout_ms"`
			RateLimit json.RawMessage `json:"rate_limit_config"`
			Transform json.RawMessage `json:"transform_config"`
			Status    string          `json:"status"`
		}
		if !decodeJSON(w, body, &in) {
			return
		}
		if in.Name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name required"})
			return
		}
		dtype := in.DestType
		if dtype == "" {
			dtype = "http"
		}
		// tunnel is a first-class destination type executed by the worker's
		// tunnel gateway (internal/delivery/tunnel_exec.go) rather than a
		// plain connector.Sender, so it is validated here explicitly.
		if _, known := connector.Get(dtype); !known && dtype != "tunnel" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown destination_type"})
			return
		}
		target, good := jsonObject(in.Target, false)
		if !good {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "target_config must be a JSON object"})
			return
		}
		auth, good := jsonObject(in.Auth, false)
		headers, good2 := jsonObject(in.Headers, false)
		retry, good3 := jsonObject(in.Retry, false)
		rl, good4 := jsonObject(in.RateLimit, false)
		if !good || !good2 || !good3 || !good4 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "configs must be JSON objects"})
			return
		}
		// transform_config is an ops array, not an object.
		tfRaw := in.Transform
		if len(tfRaw) == 0 {
			tfRaw = json.RawMessage("[]")
		}
		if !json.Valid(tfRaw) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "transform_config must be valid JSON"})
			return
		}
		timeout := 10000
		if in.TimeoutMs != nil {
			timeout = *in.TimeoutMs
		}
		if timeout <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "timeout_ms must be positive"})
			return
		}
		status := in.Status
		if status == "" {
			status = "enabled"
		}
		if !validDestStatuses[status] {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown status"})
			return
		}
		pub, err := newToken("dst_")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "key generation failed"})
			return
		}
		encTarget, err := secrets.EncryptJSONB([]byte(toJSON(target)), secrets.AADDestTarget)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "encryption failed"})
			return
		}
		encAuth, err := secrets.EncryptJSONB([]byte(toJSON(auth)), secrets.AADDestAuth)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "encryption failed"})
			return
		}
		encHeaders, err := secrets.EncryptJSONB([]byte(toJSON(headers)), secrets.AADDestHeaders)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "encryption failed"})
			return
		}
		var id string
		err = pool.QueryRow(r.Context(), `
			INSERT INTO destinations (environment_id, name, public_key, destination_type, target_config,
			                          auth_config, headers, retry_policy, timeout_ms, rate_limit_config,
			                          transform_config, status)
			VALUES ($1::uuid, $2, $3, $4, $5::jsonb, $6::jsonb, $7::jsonb, $8::jsonb, $9, $10::jsonb, $11::jsonb, $12)
			RETURNING id::text
		`, envID(r), in.Name, pub, dtype, encTarget, encAuth, encHeaders,
			toJSON(retry), timeout, toJSON(rl), string(tfRaw), status).Scan(&id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "create failed"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"id": id, "name": in.Name, "public_key": pub,
			"destination_type": dtype, "status": status,
		})
	}
}

func listDestinations(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := pool.Query(r.Context(), `
			SELECT id::text, name, public_key, destination_type, status, target_config
			FROM destinations WHERE environment_id = $1::uuid ORDER BY created_at DESC LIMIT 100
		`, envID(r))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id, name, pub, dtype, status string
			var target []byte
			if err := rows.Scan(&id, &name, &pub, &dtype, &status, &target); err != nil {
				continue
			}
			target, _ = secrets.DecryptJSONB(target, secrets.AADDestTarget)
			out = append(out, map[string]any{
				"id": id, "name": name, "public_key": pub,
				"destination_type": dtype, "status": status,
				"target_summary": targetSummary(dtype, target),
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out})
	}
}

func getDestination(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m, err := fetchDestination(r.Context(), pool, envID(r), r.PathValue("destination_id"))
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "destination not found"})
			return
		}
		writeJSON(w, http.StatusOK, m)
	}
}

type destRawRow struct {
	ID, Name, PublicKey, Type, Status string
	Timeout                           int
	Target, Auth, Headers, Retry      []byte
	RateLimit, Transform              []byte
}

func fetchDestinationRaw(ctx context.Context, pool *pgxpool.Pool, env, ref string) (*destRawRow, error) {
	var r destRawRow
	err := pool.QueryRow(ctx, `
		SELECT id::text, name, public_key, destination_type, status, timeout_ms,
		       target_config, auth_config, headers, retry_policy, rate_limit_config, transform_config
		FROM destinations WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2)
	`, env, ref).Scan(&r.ID, &r.Name, &r.PublicKey, &r.Type, &r.Status, &r.Timeout,
		&r.Target, &r.Auth, &r.Headers, &r.Retry, &r.RateLimit, &r.Transform)
	if err != nil {
		return nil, err
	}
	if r.Target, err = secrets.DecryptJSONB(r.Target, secrets.AADDestTarget); err != nil {
		return nil, err
	}
	if r.Auth, err = secrets.DecryptJSONB(r.Auth, secrets.AADDestAuth); err != nil {
		return nil, err
	}
	if r.Headers, err = secrets.DecryptJSONB(r.Headers, secrets.AADDestHeaders); err != nil {
		return nil, err
	}
	return &r, nil
}

// fetchDestination returns the API-facing (masked) destination detail.
func fetchDestination(ctx context.Context, pool *pgxpool.Pool, env, ref string) (map[string]any, error) {
	r, err := fetchDestinationRaw(ctx, pool, env, ref)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id": r.ID, "name": r.Name, "public_key": r.PublicKey, "destination_type": r.Type,
		"status": r.Status, "timeout_ms": r.Timeout,
		"target_config":     maskJSONObject(r.Target, secretKeysForDest(r.Type), false),
		"auth_config":       maskJSONObject(r.Auth, map[string]bool{"token": true, "secret": true, "password": true}, false),
		"headers":           maskJSONObject(r.Headers, nil, true),
		"retry_policy":      json.RawMessage(r.Retry),
		"rate_limit_config": json.RawMessage(r.RateLimit),
		"transform_config":  json.RawMessage(r.Transform),
	}, nil
}

func patchDestination(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ref := r.PathValue("destination_id")
		body, ok := readBody(w, r, 1<<16)
		if !ok {
			return
		}
		var in struct {
			Name      *string         `json:"name"`
			Status    *string         `json:"status"`
			TimeoutMs *int            `json:"timeout_ms"`
			Target    json.RawMessage `json:"target_config"`
			Auth      json.RawMessage `json:"auth_config"`
			Headers   json.RawMessage `json:"headers"`
			Retry     json.RawMessage `json:"retry_policy"`
			RateLimit json.RawMessage `json:"rate_limit_config"`
			Transform json.RawMessage `json:"transform_config"`
		}
		if !decodeJSON(w, body, &in) {
			return
		}
		sets := []string{}
		args := []any{envID(r), ref}
		ph := func() string { return "$" + strconv.Itoa(len(args)) }
		if in.Name != nil {
			if *in.Name == "" {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name must not be empty"})
				return
			}
			args = append(args, *in.Name)
			sets = append(sets, "name = "+ph())
		}
		if in.Status != nil {
			if !validDestStatuses[*in.Status] {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown status"})
				return
			}
			args = append(args, *in.Status)
			sets = append(sets, "status = "+ph())
		}
		if in.TimeoutMs != nil {
			if *in.TimeoutMs <= 0 {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "timeout_ms must be positive"})
				return
			}
			args = append(args, *in.TimeoutMs)
			sets = append(sets, "timeout_ms = "+ph())
		}
		if len(in.Target) > 0 || len(in.Auth) > 0 || len(in.Headers) > 0 {
			cur, cerr := fetchDestinationRaw(r.Context(), pool, envID(r), ref)
			if cerr != nil {
				writeJSON(w, http.StatusNotFound, map[string]any{"error": "destination not found"})
				return
			}
			if len(in.Target) > 0 {
				v, good := jsonObject(in.Target, true)
				if !good || v == nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": "target_config must be a JSON object"})
					return
				}
				merged, merr := mergeMaskedObject(cur.Target, []byte(toJSON(v)), secretKeysForDest(cur.Type), false, true)
				if merr != nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid target_config"})
					return
				}
				enc, eerr := secrets.EncryptJSONB(merged, secrets.AADDestTarget)
				if eerr != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "encryption failed"})
					return
				}
				args = append(args, enc)
				sets = append(sets, "target_config = "+ph()+"::jsonb")
			}
			if len(in.Auth) > 0 {
				v, good := jsonObject(in.Auth, true)
				if !good || v == nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": "auth_config must be a JSON object"})
					return
				}
				m, _ := v.(map[string]any)
				typ, _ := m["type"].(string)
				merged, merr := mergeMaskedObject(cur.Auth, []byte(toJSON(v)),
					map[string]bool{"token": true, "secret": true, "password": true}, false, typ != "none")
				if merr != nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid auth_config"})
					return
				}
				enc, eerr := secrets.EncryptJSONB(merged, secrets.AADDestAuth)
				if eerr != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "encryption failed"})
					return
				}
				args = append(args, enc)
				sets = append(sets, "auth_config = "+ph()+"::jsonb")
			}
			if len(in.Headers) > 0 {
				v, good := jsonObject(in.Headers, true)
				if !good || v == nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": "headers must be a JSON object"})
					return
				}
				merged, merr := mergeMaskedObject(cur.Headers, []byte(toJSON(v)), nil, true, true)
				if merr != nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid headers"})
					return
				}
				enc, eerr := secrets.EncryptJSONB(merged, secrets.AADDestHeaders)
				if eerr != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "encryption failed"})
					return
				}
				args = append(args, enc)
				sets = append(sets, "headers = "+ph()+"::jsonb")
			}
		}
		if len(in.Retry) > 0 {
			v, good := jsonObject(in.Retry, true)
			if !good || v == nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "retry_policy must be a JSON object"})
				return
			}
			args = append(args, toJSON(v))
			sets = append(sets, "retry_policy = "+ph()+"::jsonb")
		}
		if len(in.RateLimit) > 0 {
			v, good := jsonObject(in.RateLimit, true)
			if !good || v == nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "rate_limit_config must be a JSON object"})
				return
			}
			args = append(args, toJSON(v))
			sets = append(sets, "rate_limit_config = "+ph()+"::jsonb")
		}
		if len(in.Transform) > 0 {
			if !json.Valid(in.Transform) {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "transform_config must be valid JSON"})
				return
			}
			args = append(args, string(in.Transform))
			sets = append(sets, "transform_config = "+ph()+"::jsonb")
		}
		if len(sets) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nothing to update"})
			return
		}
		q := `UPDATE destinations SET ` + joinSets(sets) + `, updated_at = now()
			WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2)`
		tag, err := pool.Exec(r.Context(), q, args...)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "update failed"})
			return
		}
		if tag.RowsAffected() == 0 {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "destination not found"})
			return
		}
		m, err := fetchDestination(r.Context(), pool, envID(r), ref)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "destination not found"})
			return
		}
		writeJSON(w, http.StatusOK, m)
	}
}

// testDestination performs one real send attempt with a synthetic payload
// through the configured connector and returns the attempt result. Nothing
// is persisted: no event, delivery, or retry is created.
func testDestination(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ref := r.PathValue("destination_id")
		var dtype, status string
		var timeout int
		var target, auth, headers []byte
		err := pool.QueryRow(r.Context(), `
			SELECT destination_type, status, timeout_ms, target_config, auth_config, headers
			FROM destinations WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2)
		`, envID(r), ref).Scan(&dtype, &status, &timeout, &target, &auth, &headers)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "destination not found"})
			return
		}
		if status != "enabled" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "destination is not enabled"})
			return
		}
		if dtype == "tunnel" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "tunnel destinations need a live agent; use route test"})
			return
		}
		sender, ok := connector.Get(dtype)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown destination type"})
			return
		}
		if target, err = secrets.DecryptJSONB(target, secrets.AADDestTarget); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not decrypt destination credentials"})
			return
		}
		if auth, err = secrets.DecryptJSONB(auth, secrets.AADDestAuth); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not decrypt destination credentials"})
			return
		}
		if headers, err = secrets.DecryptJSONB(headers, secrets.AADDestHeaders); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not decrypt destination credentials"})
			return
		}
		var targetCfg, authCfg map[string]any
		var headerCfg map[string]string
		_ = json.Unmarshal(target, &targetCfg)
		_ = json.Unmarshal(auth, &authCfg)
		_ = json.Unmarshal(headers, &headerCfg)
		if targetCfg == nil {
			targetCfg = map[string]any{}
		}
		tm := time.Duration(timeout) * time.Millisecond
		if tm <= 0 {
			tm = 10 * time.Second
		}
		body := []byte(`{"test":true,"event_type":"test","source":"payloadfox-test"}`)
		start := time.Now()
		res := sender.Send(r.Context(), connector.Config{
			Target:     targetCfg,
			Headers:    headerCfg,
			Auth:       authCfg,
			Timeout:    tm,
			EventID:    "evt_test",
			DeliveryID: "dlv_test",
			EventType:  "test",
		}, body)
		latMs := int(time.Since(start).Milliseconds())
		out := map[string]any{"attempt_number": 1, "latency_ms": latMs}
		if res.Status != 0 {
			out["response_status"] = res.Status
		} else {
			out["response_status"] = nil
		}
		if res.ErrMsg != "" {
			out["error_message"] = res.ErrMsg
		} else {
			out["error_message"] = nil
		}
		out["error_code"] = nil
		if !res.OK {
			out["error_code"] = map[bool]string{true: "retryable", false: "permanent"}[res.Retry]
		}
		writeJSON(w, http.StatusOK, out)
	}
}

// ---------- routes ----------

// resolveRefs maps destination ids or public keys to ids, all within the
// environment. Unknown refs fail the whole operation: a route must never
// point at a destination the caller cannot see.
func resolveRefs(ctx context.Context, pool *pgxpool.Pool, env string, refs []string) ([]string, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(refs))
	for _, ref := range refs {
		var id string
		err := pool.QueryRow(ctx, `
			SELECT id::text FROM destinations
			WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2)
		`, env, ref).Scan(&id)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func resolveSource(ctx context.Context, pool *pgxpool.Pool, env, ref string) (string, error) {
	var id string
	err := pool.QueryRow(ctx, `
		SELECT id::text FROM sources
		WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2 OR endpoint_key_hash = $3)
	`, env, ref, secrets.KeyHash(ref)).Scan(&id)
	return id, err
}

func createRoute(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, ok := readBody(w, r, 1<<16)
		if !ok {
			return
		}
		var in struct {
			Name       string          `json:"name"`
			Source     string          `json:"source"`
			DestRefs   []string        `json:"destinations"`
			Priority   *int            `json:"priority"`
			MatchMode  string          `json:"match_mode"`
			Conditions json.RawMessage `json:"conditions"`
			DestMode   string          `json:"destination_mode"`
			Status     string          `json:"status"`
		}
		if !decodeJSON(w, body, &in) {
			return
		}
		if in.Name == "" || in.Source == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name and source required"})
			return
		}
		matchMode := in.MatchMode
		if matchMode == "" {
			matchMode = "all_matching"
		}
		if !validMatchModes[matchMode] {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown match_mode"})
			return
		}
		destMode := in.DestMode
		if destMode == "" {
			destMode = "parallel"
		}
		if !validDestModes[destMode] {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown destination_mode"})
			return
		}
		if !delivery.SupportedDestMode(destMode) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": delivery.UnsupportedModeError(destMode)})
			return
		}
		status := in.Status
		if status == "" {
			status = "enabled"
		}
		if !validStatuses[status] {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown status"})
			return
		}
		conds := in.Conditions
		if len(conds) == 0 {
			conds = json.RawMessage("[]")
		}
		var condArr []any
		if err := json.Unmarshal(conds, &condArr); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "conditions must be a JSON array"})
			return
		}
		priority := 100
		if in.Priority != nil {
			priority = *in.Priority
		}
		srcID, err := resolveSource(r.Context(), pool, envID(r), in.Source)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "source not found in this environment"})
			return
		}
		destIDs, err := resolveRefs(r.Context(), pool, envID(r), in.DestRefs)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown destination ref"})
			return
		}
		pub, err := newToken("rte_")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "key generation failed"})
			return
		}
		tx, err := pool.Begin(r.Context())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "db failure"})
			return
		}
		defer tx.Rollback(r.Context())
		var id string
		err = tx.QueryRow(r.Context(), `
			INSERT INTO routes (environment_id, source_id, name, public_key, priority,
			                    match_mode, conditions, destination_mode, status)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7::jsonb, $8, $9)
			RETURNING id::text
		`, envID(r), srcID, in.Name, pub, priority, matchMode, string(conds), destMode, status).Scan(&id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "create failed"})
			return
		}
		for i, did := range destIDs {
			if _, err := tx.Exec(r.Context(), `
				INSERT INTO route_destinations (route_id, destination_id, execution_order, is_enabled)
				VALUES ($1::uuid, $2::uuid, $3, true)
			`, id, did, i); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "link failed"})
				return
			}
		}
		if err := tx.Commit(r.Context()); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "commit failed"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"id": id, "name": in.Name, "public_key": pub, "status": status,
			"destinations": len(destIDs),
		})
	}
}

func listRoutes(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := pool.Query(r.Context(), `
			SELECT r.id::text, r.name, r.public_key, r.priority, r.match_mode,
			       r.destination_mode, r.status, COUNT(rd.destination_id)::int AS dests,
			       r.source_id::text, COALESCE(s.name,''), COALESCE(s.source_type,'')
			FROM routes r JOIN sources s ON s.id = r.source_id
			LEFT JOIN route_destinations rd ON rd.route_id = r.id
			WHERE r.environment_id = $1::uuid
			GROUP BY r.id, s.name, s.source_type ORDER BY r.priority, r.created_at LIMIT 100
		`, envID(r))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id, name, pub, mm, dm, status, srcID, srcName, srcType string
			var prio, dests int
			if err := rows.Scan(&id, &name, &pub, &prio, &mm, &dm, &status, &dests, &srcID, &srcName, &srcType); err != nil {
				continue
			}
			out = append(out, map[string]any{
				"id": id, "name": name, "public_key": pub, "priority": prio,
				"match_mode": mm, "destination_mode": dm, "status": status,
				"destinations": dests, "source_id": srcID, "source_name": srcName, "source_type": srcType,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out})
	}
}

func fetchRoute(ctx context.Context, pool *pgxpool.Pool, env, ref string) (map[string]any, error) {
	var id, name, pub, srcID, srcName, srcType, srcKey, status, mm, dm string
	var prio int
	var conds []byte
	err := pool.QueryRow(ctx, `
		SELECT r.id::text, r.name, r.public_key, r.source_id::text, s.name, s.source_type, s.endpoint_key,
		       r.status, r.priority, r.match_mode, r.destination_mode, r.conditions
		FROM routes r JOIN sources s ON s.id = r.source_id
		WHERE r.environment_id = $1::uuid AND (r.id::text = $2 OR r.public_key = $2)
	`, env, ref).Scan(&id, &name, &pub, &srcID, &srcName, &srcType, &srcKey, &status, &prio, &mm, &dm, &conds)
	if err != nil {
		return nil, err
	}
	if dec, derr := secrets.Decrypt(srcKey, secrets.AADSourceEndpoint); derr == nil {
		srcKey = string(dec)
	}
	drows, err := pool.Query(ctx, `
		SELECT d.id::text, d.public_key, d.name, d.destination_type, d.status, d.target_config,
		       rd.execution_order, rd.is_enabled
		FROM route_destinations rd JOIN destinations d ON d.id = rd.destination_id
		WHERE rd.route_id = $1::uuid ORDER BY rd.execution_order
	`, id)
	if err != nil {
		return nil, err
	}
	defer drows.Close()
	dests := []map[string]any{}
	for drows.Next() {
		var did, dpub, dname, dtype, dstatus string
		var target []byte
		var order int
		var enabled bool
		if err := drows.Scan(&did, &dpub, &dname, &dtype, &dstatus, &target, &order, &enabled); err != nil {
			continue
		}
		target, _ = secrets.DecryptJSONB(target, secrets.AADDestTarget)
		dests = append(dests, map[string]any{
			"id": did, "public_key": dpub, "name": dname, "destination_type": dtype,
			"status": dstatus, "target_summary": targetSummary(dtype, target),
			"execution_order": order, "is_enabled": enabled,
		})
	}
	return map[string]any{
		"id": id, "name": name, "public_key": pub, "source_id": srcID,
		"source": map[string]any{
			"id": srcID, "name": srcName, "source_type": srcType, "endpoint_key": srcKey,
		},
		"status": status, "priority": prio, "match_mode": mm,
		"destination_mode": dm, "conditions": json.RawMessage(conds),
		"destination_refs": dests,
	}, nil
}

func getRoute(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m, err := fetchRoute(r.Context(), pool, envID(r), r.PathValue("route_id"))
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "route not found"})
			return
		}
		writeJSON(w, http.StatusOK, m)
	}
}

func patchRoute(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ref := r.PathValue("route_id")
		body, ok := readBody(w, r, 1<<16)
		if !ok {
			return
		}
		var in struct {
			Name       *string         `json:"name"`
			Status     *string         `json:"status"`
			Priority   *int            `json:"priority"`
			MatchMode  *string         `json:"match_mode"`
			DestMode   *string         `json:"destination_mode"`
			Conditions json.RawMessage `json:"conditions"`
			Source     *string         `json:"source"`
			DestRefs   []string        `json:"destinations"`
			HasDests   bool            `json:"-"`
		}
		var raw map[string]json.RawMessage
		if !decodeJSON(w, body, &raw) {
			return
		}
		rb, _ := json.Marshal(raw)
		if !decodeJSON(w, rb, &in) {
			return
		}
		if _, present := raw["destinations"]; present {
			in.HasDests = true
		}
		sets := []string{}
		args := []any{envID(r), ref}
		ph := func() string { return "$" + strconv.Itoa(len(args)) }
		if in.Name != nil {
			if *in.Name == "" {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name must not be empty"})
				return
			}
			args = append(args, *in.Name)
			sets = append(sets, "name = "+ph())
		}
		if in.Status != nil {
			if !validStatuses[*in.Status] {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown status"})
				return
			}
			args = append(args, *in.Status)
			sets = append(sets, "status = "+ph())
		}
		if in.Priority != nil {
			args = append(args, *in.Priority)
			sets = append(sets, "priority = "+ph())
		}
		if in.MatchMode != nil {
			if !validMatchModes[*in.MatchMode] {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown match_mode"})
				return
			}
			args = append(args, *in.MatchMode)
			sets = append(sets, "match_mode = "+ph())
		}
		if in.DestMode != nil {
			if !validDestModes[*in.DestMode] {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown destination_mode"})
				return
			}
			if !delivery.SupportedDestMode(*in.DestMode) {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": delivery.UnsupportedModeError(*in.DestMode)})
				return
			}
			args = append(args, *in.DestMode)
			sets = append(sets, "destination_mode = "+ph())
		}
		if len(in.Conditions) > 0 {
			var arr []any
			if err := json.Unmarshal(in.Conditions, &arr); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "conditions must be a JSON array"})
				return
			}
			args = append(args, string(in.Conditions))
			sets = append(sets, "conditions = "+ph()+"::jsonb")
		}
		if in.Source != nil {
			srcID, err := resolveSource(r.Context(), pool, envID(r), *in.Source)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "source not found in this environment"})
				return
			}
			args = append(args, srcID)
			sets = append(sets, "source_id = "+ph()+"::uuid")
		}
		var destIDs []string
		if in.HasDests {
			var err error
			if destIDs, err = resolveRefs(r.Context(), pool, envID(r), in.DestRefs); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown destination ref"})
				return
			}
		}
		if len(sets) == 0 && !in.HasDests {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nothing to update"})
			return
		}
		tx, err := pool.Begin(r.Context())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "db failure"})
			return
		}
		defer tx.Rollback(r.Context())
		if len(sets) > 0 {
			q := `UPDATE routes SET ` + joinSets(sets) + `, updated_at = now()
				WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2)`
			tag, err := tx.Exec(r.Context(), q, args...)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "update failed"})
				return
			}
			if tag.RowsAffected() == 0 {
				writeJSON(w, http.StatusNotFound, map[string]any{"error": "route not found"})
				return
			}
		}
		var routeID string
		if err := tx.QueryRow(r.Context(), `
			SELECT id::text FROM routes
			WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2)
		`, envID(r), ref).Scan(&routeID); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "route not found"})
			return
		}
		if in.HasDests {
			if _, err := tx.Exec(r.Context(), `DELETE FROM route_destinations WHERE route_id = $1::uuid`, routeID); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "link update failed"})
				return
			}
			for i, did := range destIDs {
				if _, err := tx.Exec(r.Context(), `
					INSERT INTO route_destinations (route_id, destination_id, execution_order, is_enabled)
					VALUES ($1::uuid, $2::uuid, $3, true)
				`, routeID, did, i); err != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "link failed"})
					return
				}
			}
		}
		if err := tx.Commit(r.Context()); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "commit failed"})
			return
		}
		m, err := fetchRoute(r.Context(), pool, envID(r), ref)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "route not found"})
			return
		}
		writeJSON(w, http.StatusOK, m)
	}
}

// setRouteStatus flips enabled/disabled; enable=true enables.
func setRouteStatus(pool *pgxpool.Pool, enable bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ref := r.PathValue("route_id")
		status := "disabled"
		if enable {
			status = "enabled"
		}
		tag, err := pool.Exec(r.Context(), `
			UPDATE routes SET status = $3, updated_at = now()
			WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2)
		`, envID(r), ref, status)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "update failed"})
			return
		}
		if tag.RowsAffected() == 0 {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "route not found"})
			return
		}
		m, err := fetchRoute(r.Context(), pool, envID(r), ref)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "route not found"})
			return
		}
		writeJSON(w, http.StatusOK, m)
	}
}

func deleteRoute(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ref := r.PathValue("route_id")
		tx, err := pool.Begin(r.Context())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "db failure"})
			return
		}
		defer tx.Rollback(r.Context())
		var routeID string
		if err := tx.QueryRow(r.Context(), `
			SELECT id::text FROM routes
			WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2)
		`, envID(r), ref).Scan(&routeID); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "route not found"})
			return
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM route_destinations WHERE route_id = $1::uuid`, routeID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "delete failed"})
			return
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM routes WHERE id = $1::uuid`, routeID); err != nil {
			if isConflict(err) {
				writeJSON(w, http.StatusConflict, map[string]any{"error": "route has delivery history"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "delete failed"})
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "commit failed"})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func deleteDestination(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ref := r.PathValue("destination_id")
		tag, err := pool.Exec(r.Context(), `
			DELETE FROM destinations WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2)
		`, envID(r), ref)
		if err != nil {
			if isConflict(err) {
				writeJSON(w, http.StatusConflict, map[string]any{"error": "destination is used by routes or deliveries"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "delete failed"})
			return
		}
		if tag.RowsAffected() == 0 {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "destination not found"})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
