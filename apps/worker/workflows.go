package main

import (
	"context"
	"log"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/workflow"
)

// outboxItem is one claimed outbox row with its event context.
type outboxItem struct {
	outbox, event, typ, env, src, etype, subject, srcKey, srcEndpoint string
	raw                                                               []byte
}

// resumeWorkflows continues suspended executions whose delay elapsed. Each
// resume commits in its own transaction, so one bad execution never blocks
// the others.
func resumeWorkflows(ctx context.Context, pool *pgxpool.Pool) {
	rows, err := pool.Query(ctx, `
		SELECT x.id::text, e.environment_id::text FROM workflow_executions x
		JOIN events e ON e.id = x.event_id
		WHERE x.status = 'suspended' AND x.resume_at <= now()
		ORDER BY x.resume_at LIMIT 20 FOR UPDATE OF x SKIP LOCKED
	`)
	if err != nil {
		log.Printf("resume claim: %v", err)
		return
	}
	type job struct{ execID, env string }
	var jobs []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.execID, &j.env); err != nil {
			rows.Close()
			log.Printf("resume scan: %v", err)
			return
		}
		jobs = append(jobs, j)
	}
	rows.Close()
	if rows.Err() != nil {
		log.Printf("resume rows: %v", rows.Err())
		return
	}
	for _, j := range jobs {
		tx, err := pool.Begin(ctx)
		if err != nil {
			log.Printf("resume begin: %v", err)
			continue
		}
		env := j.env
		rerr := workflow.ResumeExecution(ctx, tx, j.execID, func(ctx context.Context, ref string) (string, error) {
			var destID string
			err := tx.QueryRow(ctx, `
				SELECT id::text FROM destinations
				WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2) AND status = 'enabled'
			`, env, ref).Scan(&destID)
			if err != nil {
				return "", err
			}
			return destID, nil
		})
		if rerr != nil {
			tx.Rollback(ctx)
			log.Printf("resume %s: %v", j.execID, rerr)
			continue
		}
		if err := tx.Commit(ctx); err != nil {
			log.Printf("resume commit %s: %v", j.execID, err)
			continue
		}
		log.Printf("resumed workflow execution %s", j.execID)
	}
}

// triggerWorkflows runs published workflows whose trigger selects the event.
// Execution rows and their deliveries commit in the caller's tx.
func triggerWorkflows(ctx context.Context, tx pgx.Tx, it outboxItem) error {
	rows, err := tx.Query(ctx, `
		SELECT w.id::text, v.id::text, v.definition
		FROM workflows w
		JOIN workflow_versions v ON v.workflow_id = w.id AND v.version = w.active_version
		WHERE w.environment_id = $1::uuid AND w.status = 'published' AND w.active_version IS NOT NULL
	`, it.env)
	if err != nil {
		return err
	}
	type wf struct {
		id, versionID string
		defRaw        []byte
	}
	var list []wf
	for rows.Next() {
		var w wf
		if err := rows.Scan(&w.id, &w.versionID, &w.defRaw); err != nil {
			rows.Close()
			return err
		}
		list = append(list, w)
	}
	rows.Close()
	if rows.Err() != nil {
		return rows.Err()
	}
	for _, w := range list {
		def, err := workflow.Parse(w.defRaw)
		if err != nil {
			log.Printf("workflow %s: bad definition: %v", w.id, err)
			continue
		}
		if !workflow.MatchTrigger(def, it.raw, it.etype, it.subject, it.src, it.srcKey, it.srcEndpoint) {
			continue
		}
		_, _, err = workflow.Execute(ctx, tx, def, workflow.ExecParams{
			WorkflowID: w.id,
			VersionID:  w.versionID,
			EventID:    it.event,
			EventType:  it.etype,
			Subject:    it.subject,
			SourceKey:  it.srcKey,
			Raw:        it.raw,
			ResolveDest: func(ctx context.Context, ref string) (string, error) {
				var destID string
				err := tx.QueryRow(ctx, `
					SELECT id::text FROM destinations
					WHERE environment_id = $1::uuid AND (id::text = $2 OR public_key = $2) AND status = 'enabled'
				`, it.env, ref).Scan(&destID)
				if err != nil {
					return "", err
				}
				return destID, nil
			},
		})
		if err != nil {
			return err
		}
	}
	return nil
}
