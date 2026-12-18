// Workflow management API: drafts, immutable versions, publish/rollback,
// dry-run testing, and execution history (PRD §5.9, OpenAPI §9.6).
package main

import (
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"net/http"
	"time"

	"github.com/stacklab-cs/payloadfox/internal/auth"
	"github.com/stacklab-cs/payloadfox/internal/tenant"
	"github.com/stacklab-cs/payloadfox/internal/workflow"
)

// envAuth enforces a management key scoped to one environment: workflows
// live in exactly one environment.
func envAuth(pool *pgxpool.Pool, h http.HandlerFunc) http.Handler {
	return auth.Middleware(pool, auth.RequireEnv(h))
}

func envID(r *http.Request) string {
	return tenant.EnvironmentID(r.Context())
}

func createWorkflow(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name string `json:"name"`
		}
		body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
		_ = json.Unmarshal(body, &in)
		if in.Name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name required"})
			return
		}
		var id string
		err := pool.QueryRow(r.Context(), `
			INSERT INTO workflows (environment_id, name) VALUES ($1::uuid, $2)
			RETURNING id::text
		`, envID(r), in.Name).Scan(&id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "create failed"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": id, "name": in.Name, "status": "draft"})
	}
}

func listWorkflows(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := pool.Query(r.Context(), `
			SELECT id::text, name, status, active_version, updated_at
			FROM workflows WHERE environment_id = $1::uuid ORDER BY updated_at DESC LIMIT 100
		`, envID(r))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var id, name, status string
			var active *int
			var updated time.Time
			if err := rows.Scan(&id, &name, &status, &active, &updated); err != nil {
				continue
			}
			out = append(out, map[string]any{
				"id": id, "name": name, "status": status,
				"active_version": active, "updated_at": updated,
			})
		}
		if out == nil {
			out = []map[string]any{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out})
	}
}

func getWorkflow(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("workflow_id")
		var wid, name, status string
		var active *int
		err := pool.QueryRow(r.Context(), `
			SELECT id::text, name, status, active_version FROM workflows
			WHERE id = $1::uuid AND environment_id = $2::uuid
		`, id, envID(r)).Scan(&wid, &name, &status, &active)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "workflow not found"})
			return
		}
		var def json.RawMessage
		var ver *int
		if active != nil {
			_ = pool.QueryRow(r.Context(), `
				SELECT definition, version FROM workflow_versions
				WHERE workflow_id = $1::uuid AND version = $2
			`, wid, *active).Scan(&def, &ver)
		}
		var latestDef json.RawMessage
		var latestVer *int
		_ = pool.QueryRow(r.Context(), `
			SELECT definition, version FROM workflow_versions
			WHERE workflow_id = $1::uuid ORDER BY version DESC LIMIT 1
		`, wid).Scan(&latestDef, &latestVer)
		writeJSON(w, http.StatusOK, map[string]any{
			"id": wid, "name": name, "status": status,
			"active_version": active, "active_definition": def,
			"latest_version": latestVer, "latest_definition": latestDef,
		})
	}
}

// saveDraft validates and stores a new immutable version (unpublished).
func saveDraft(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("workflow_id")
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
			return
		}
		var in struct {
			Definition json.RawMessage `json:"definition"`
		}
		if err := json.Unmarshal(body, &in); err != nil || len(in.Definition) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "definition required"})
			return
		}
		def, err := workflow.Parse(in.Definition)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if errs := workflow.Validate(def); len(errs) > 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid definition", "details": errs})
			return
		}
		var exists bool
		err = pool.QueryRow(r.Context(), `
			SELECT true FROM workflows WHERE id = $1::uuid AND environment_id = $2::uuid
		`, id, envID(r)).Scan(&exists)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "workflow not found"})
			return
		}
		var ver int
		err = pool.QueryRow(r.Context(), `
			INSERT INTO workflow_versions (workflow_id, version, definition)
			SELECT $1::uuid, COALESCE(max(version),0)+1, $2::jsonb FROM workflow_versions WHERE workflow_id = $1::uuid
			RETURNING version
		`, id, string(in.Definition)).Scan(&ver)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "draft save failed"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"workflow_id": id, "version": ver, "status": "draft"})
	}
}

// validateDefinition checks a definition without storing it.
func validateDefinition(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
			return
		}
		var in struct {
			Definition json.RawMessage `json:"definition"`
		}
		if err := json.Unmarshal(body, &in); err != nil || len(in.Definition) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "definition required"})
			return
		}
		def, err := workflow.Parse(in.Definition)
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"valid": false, "errors": []string{err.Error()}})
			return
		}
		errs := workflow.Validate(def)
		if len(errs) == 0 {
			writeJSON(w, http.StatusOK, map[string]any{"valid": true, "errors": []string{}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"valid": false, "errors": errs})
		_ = pool
	}
}

// publishVersion marks a version immutable-current; rollback moves the
// pointer to an older published version. History is never rewritten.
func publishVersion(pool *pgxpool.Pool, rollback bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("workflow_id")
		var in struct {
			Version int `json:"version"`
		}
		body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
		if err := json.Unmarshal(body, &in); err != nil || in.Version <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "version required"})
			return
		}
		tx, err := pool.Begin(r.Context())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "db failure"})
			return
		}
		defer tx.Rollback(r.Context())
		var defRaw []byte
		var published bool
		err = tx.QueryRow(r.Context(), `
			SELECT (v.published_at IS NOT NULL), v.definition FROM workflow_versions v
			JOIN workflows w ON w.id = v.workflow_id
			WHERE v.workflow_id = $1::uuid AND v.version = $2 AND w.environment_id = $3::uuid
		`, id, in.Version, envID(r)).Scan(&published, &defRaw)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "version not found"})
			return
		}
		def, err := workflow.Parse(defRaw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "stored definition corrupt"})
			return
		}
		if errs := workflow.Validate(def); len(errs) > 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "version invalid", "details": errs})
			return
		}
		if rollback && !published {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "can only roll back to a published version"})
			return
		}
		if _, err := tx.Exec(r.Context(), `
			UPDATE workflow_versions SET published_at = COALESCE(published_at, now())
			WHERE workflow_id = $1::uuid AND version = $2
		`, id, in.Version); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "publish failed"})
			return
		}
		seenDest := map[string]bool{}
		destIDs := []string{}
		for _, d := range workflow.CollectDestinations(def) {
			if !seenDest[d] {
				seenDest[d] = true
				destIDs = append(destIDs, d)
			}
		}
		if len(destIDs) > 0 {
			var n int
			err = tx.QueryRow(r.Context(), `
				SELECT count(*) FROM destinations d
				JOIN environments e ON e.id = d.environment_id
				JOIN projects p ON p.id = e.project_id
				WHERE p.organization_id::text = $1 AND (d.id::text = ANY($2) OR d.public_key = ANY($2))
			`, orgID(r), destIDs).Scan(&n)
			if err != nil || n != len(destIDs) {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown destination in deliver step"})
				return
			}
		}
		if _, err := tx.Exec(r.Context(), `
			UPDATE workflows SET status = 'published', active_version = $2, updated_at = now()
			WHERE id = $1::uuid
		`, id, in.Version); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "activate failed"})
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "commit failed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"workflow_id": id, "active_version": in.Version})
	}
}

func listVersions(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("workflow_id")
		rows, err := pool.Query(r.Context(), `
			SELECT v.version, v.published_at, v.created_at FROM workflow_versions v
			JOIN workflows w ON w.id = v.workflow_id
			WHERE v.workflow_id = $1::uuid AND w.environment_id = $2::uuid
			ORDER BY v.version DESC
		`, id, envID(r))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var v int
			var pub *time.Time
			var created time.Time
			if err := rows.Scan(&v, &pub, &created); err != nil {
				continue
			}
			out = append(out, map[string]any{"version": v, "published_at": pub, "created_at": created})
		}
		if out == nil {
			out = []map[string]any{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out})
	}
}

// testWorkflow dry-runs a stored version (or supplied definition) against a
// sample payload: no events, deliveries, or executions are created.
func testWorkflow(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("workflow_id")
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
			return
		}
		var in struct {
			Payload    json.RawMessage `json:"payload"`
			EventType  string          `json:"event_type"`
			Subject    string          `json:"subject"`
			Version    int             `json:"version"`
			Definition json.RawMessage `json:"definition"`
		}
		if err := json.Unmarshal(body, &in); err != nil || len(in.Payload) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "payload required"})
			return
		}
		var defRaw []byte
		ver := in.Version
		if len(in.Definition) > 0 {
			defRaw = in.Definition
		} else {
			q := `SELECT v.definition, v.version FROM workflow_versions v
				JOIN workflows w ON w.id = v.workflow_id
				WHERE v.workflow_id = $1::uuid AND w.environment_id = $2::uuid`
			args := []any{id, envID(r)}
			if ver > 0 {
				q += ` AND v.version = $3`
				args = append(args, ver)
			} else {
				q += ` AND v.version = w.active_version`
			}
			if err := pool.QueryRow(r.Context(), q, args...).Scan(&defRaw, &ver); err != nil {
				writeJSON(w, http.StatusNotFound, map[string]any{"error": "version not found"})
				return
			}
		}
		def, err := workflow.Parse(defRaw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "stored definition corrupt"})
			return
		}
		matched, preview, dests, trace, activeEdges, derr := workflow.DryRunDetailed(def, in.Payload, in.EventType, in.Subject, "test")
		resp := map[string]any{
			"matched": matched, "version": ver,
			"would_deliver": dests, "trace": trace, "active_edges": activeEdges,
		}
		if len(preview) > 0 {
			resp["preview"] = json.RawMessage(preview)
		}
		if derr != nil {
			resp["error"] = derr.Error()
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func listExecutions(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("workflow_id")
		q := r.URL.Query()
		limit := clampLimit(q.Get("limit"))
		rows, err := pool.Query(r.Context(), `
			SELECT x.id::text, x.workflow_version_id::text, x.event_id::text,
			       x.status, x.started_at, x.completed_at, x.execution_context
			FROM workflow_executions x
			JOIN workflows wf ON wf.id = x.workflow_id
			WHERE x.workflow_id = $1::uuid AND wf.environment_id = $2::uuid
			ORDER BY x.started_at DESC LIMIT $3
		`, id, envID(r), limit)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var eid, vid, evid, status string
			var started time.Time
			var completed *time.Time
			var ctx json.RawMessage
			if err := rows.Scan(&eid, &vid, &evid, &status, &started, &completed, &ctx); err != nil {
				continue
			}
			out = append(out, map[string]any{
				"id": eid, "workflow_version_id": vid, "event_id": evid,
				"status": status, "started_at": started, "completed_at": completed,
				"execution_context": ctx,
			})
		}
		if out == nil {
			out = []map[string]any{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out})
	}
}

func getExecution(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("execution_id")
		var m = map[string]any{}
		var eid, wid, vid, evid, status string
		var started time.Time
		var completed *time.Time
		var ctx json.RawMessage
		err := pool.QueryRow(r.Context(), `
			SELECT x.id::text, x.workflow_id::text, x.workflow_version_id::text, x.event_id::text,
			       x.status, x.started_at, x.completed_at, x.execution_context
			FROM workflow_executions x
			JOIN workflows wf ON wf.id = x.workflow_id
			WHERE x.id = $1::uuid AND wf.environment_id = $2::uuid
		`, id, envID(r)).Scan(&eid, &wid, &vid, &evid, &status, &started, &completed, &ctx)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "execution not found"})
			return
		}
		m = map[string]any{
			"id": eid, "workflow_id": wid, "workflow_version_id": vid, "event_id": evid,
			"status": status, "started_at": started, "completed_at": completed,
			"execution_context": ctx,
		}
		writeJSON(w, http.StatusOK, m)
	}
}
