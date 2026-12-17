// Package ingestion persists inbound events with transactional outbox
// semantics: the event row and its outbox record commit atomically, so a
// 202 response is only sent after durable persistence (PRD §5.3, TDD §2).
package ingestion

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// newPublicKey generates a prefixed random key (evt_...).
func newPublicKey(prefix string) (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b[:]), nil
}

// PersistEvent stores the raw payload plus normalized envelope and queues
// the outbox record in the same transaction. It returns the event UUID.
func PersistEvent(ctx context.Context, pool *pgxpool.Pool, sourceID, envID, externalID, eventType string, raw []byte) (string, error) {
	key, err := newPublicKey("evt_")
	if err != nil {
		return "", err
	}
	typeJSON, err := json.Marshal(eventType)
	if err != nil {
		return "", err
	}
	normalized := fmt.Sprintf(`{"specversion":"1.0","type":%s,"time":%q}`,
		typeJSON, time.Now().UTC().Format(time.RFC3339))
	tx, err := pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var eventID string
	err = tx.QueryRow(ctx, `
		INSERT INTO events (public_key, environment_id, source_id, external_event_id, event_type, raw_payload, normalized_payload)
		VALUES ($1, $2, $3, NULLIF($4,''), $5, $6::jsonb, $7::jsonb)
		RETURNING id::text
	`, key, envID, sourceID, externalID, eventType, string(raw), normalized).Scan(&eventID)
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO outbox_events (aggregate_type, aggregate_id, event_type)
		VALUES ('event', $1::uuid, 'event.received')
	`, eventID)
	if err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return eventID, nil
}
