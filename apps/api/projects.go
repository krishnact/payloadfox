// Projects and environments: the org-scoped containers that sources,
// destinations, routes, and workflows live inside. Signup creates one of
// each automatically (users.go); these endpoints let a dashboard user add
// more (e.g. a "staging" environment next to "production").
package main

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
)

func listProjects(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := pool.Query(r.Context(), `
			SELECT id::text, name, slug FROM projects
			WHERE organization_id = $1::uuid ORDER BY created_at
		`, orgID(r))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		type proj struct{ ID, Name, Slug string }
		out := []proj{}
		for rows.Next() {
			var p proj
			if rows.Scan(&p.ID, &p.Name, &p.Slug) == nil {
				out = append(out, p)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out})
	}
}

func createProject(pool *pgxpool.Pool) http.HandlerFunc {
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
		slug := slugify(in.Name)
		var id string
		err := pool.QueryRow(r.Context(), `
			INSERT INTO projects (organization_id, name, slug) VALUES ($1::uuid, $2, $3)
			RETURNING id::text
		`, orgID(r), in.Name, slug).Scan(&id)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "a project with that name already exists"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": id, "name": in.Name, "slug": slug})
	}
}

func listEnvironments(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := pool.Query(r.Context(), `
			SELECT e.id::text, e.name, e.slug, e.project_id::text, p.name
			FROM environments e JOIN projects p ON p.id = e.project_id
			WHERE p.organization_id = $1::uuid ORDER BY e.created_at
		`, orgID(r))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		type env struct{ ID, Name, Slug, ProjectID, ProjectName string }
		out := []env{}
		for rows.Next() {
			var e env
			if rows.Scan(&e.ID, &e.Name, &e.Slug, &e.ProjectID, &e.ProjectName) == nil {
				out = append(out, e)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out})
	}
}

func createEnvironment(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name      string `json:"name"`
			ProjectID string `json:"project_id"`
		}
		body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
		_ = json.Unmarshal(body, &in)
		if in.Name == "" || in.ProjectID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name and project_id required"})
			return
		}
		var owned bool
		if err := pool.QueryRow(r.Context(), `
			SELECT EXISTS(SELECT 1 FROM projects WHERE id = $1::uuid AND organization_id = $2::uuid)
		`, in.ProjectID, orgID(r)).Scan(&owned); err != nil || !owned {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "project not found in this organization"})
			return
		}
		slug := slugify(in.Name)
		var id string
		err := pool.QueryRow(r.Context(), `
			INSERT INTO environments (project_id, name, slug) VALUES ($1::uuid, $2, $3)
			RETURNING id::text
		`, in.ProjectID, in.Name, slug).Scan(&id)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "an environment with that name already exists in this project"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": id, "name": in.Name, "slug": slug, "project_id": in.ProjectID})
	}
}
