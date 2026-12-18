// Startup migration: encrypts legacy plaintext credentials in place and
// backfills endpoint_key_hash blind indexes. Idempotent and safe across
// concurrent API replicas thanks to a transaction-scoped advisory lock.
package main

import (
	"context"
	"encoding/json"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/secrets"
)

func migrateSecretsAtRest(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(774213)`); err != nil {
		return err
	}

	// --- sources ---
	type srcRow struct {
		id, ep, auth, sig, hash string
	}
	rows, err := tx.Query(ctx, `
		SELECT id::text, endpoint_key, COALESCE(auth_config::text,'{}'), COALESCE(signature_config::text,'{}'),
		       COALESCE(endpoint_key_hash,'')
		FROM sources FOR UPDATE
	`)
	if err != nil {
		return err
	}
	var srcs []srcRow
	for rows.Next() {
		var r srcRow
		if err := rows.Scan(&r.id, &r.ep, &r.auth, &r.sig, &r.hash); err != nil {
			rows.Close()
			return err
		}
		srcs = append(srcs, r)
	}
	rows.Close()
	if rows.Err() != nil {
		return rows.Err()
	}
	nSrc := 0
	for _, r := range srcs {
		epPlain := r.ep
		if secrets.IsEncrypted(epPlain) {
			dec, err := secrets.Decrypt(epPlain, secrets.AADSourceEndpoint)
			if err != nil {
				return err
			}
			epPlain = string(dec)
		}
		epEnc := r.ep
		changed := false
		if !secrets.IsEncrypted(epEnc) {
			epEnc, err = secrets.Encrypt([]byte(epPlain), secrets.AADSourceEndpoint)
			if err != nil {
				return err
			}
			changed = true
		}
		hash := secrets.KeyHash(epPlain)
		if r.hash != hash {
			changed = true
		}
		auth := []byte(r.auth)
		if !secrets.IsJSONBEncrypted(auth) {
			enc, err := secrets.EncryptJSONB(auth, secrets.AADSourceAuth)
			if err != nil {
				return err
			}
			auth = []byte(enc)
			changed = true
		}
		sig := []byte(r.sig)
		if !secrets.IsJSONBEncrypted(sig) {
			enc, err := secrets.EncryptJSONB(sig, secrets.AADSourceSignature)
			if err != nil {
				return err
			}
			sig = []byte(enc)
			changed = true
		}
		if !changed {
			continue
		}
		if _, err := tx.Exec(ctx, `
			UPDATE sources SET endpoint_key=$2, endpoint_key_hash=$3,
			       auth_config=$4::jsonb, signature_config=$5::jsonb WHERE id=$1::uuid
		`, r.id, epEnc, hash, string(auth), string(sig)); err != nil {
			return err
		}
		nSrc++
	}

	// --- destinations ---
	type dstRow struct {
		id, dtype, target, auth, headers string
	}
	drows, err := tx.Query(ctx, `
		SELECT id::text, destination_type, COALESCE(target_config::text,'{}'),
		       COALESCE(auth_config::text,'{}'), COALESCE(headers::text,'{}')
		FROM destinations FOR UPDATE
	`)
	if err != nil {
		return err
	}
	var dsts []dstRow
	for drows.Next() {
		var r dstRow
		if err := drows.Scan(&r.id, &r.dtype, &r.target, &r.auth, &r.headers); err != nil {
			drows.Close()
			return err
		}
		dsts = append(dsts, r)
	}
	drows.Close()
	if drows.Err() != nil {
		return drows.Err()
	}
	nDst := 0
	for _, r := range dsts {
		target, auth, headers := []byte(r.target), []byte(r.auth), []byte(r.headers)
		changed := false
		if !secrets.IsJSONBEncrypted(target) {
			enc, err := secrets.EncryptJSONB(target, secrets.AADDestTarget)
			if err != nil {
				return err
			}
			target = []byte(enc)
			changed = true
		}
		if !secrets.IsJSONBEncrypted(auth) {
			enc, err := secrets.EncryptJSONB(auth, secrets.AADDestAuth)
			if err != nil {
				return err
			}
			auth = []byte(enc)
			changed = true
		}
		if !secrets.IsJSONBEncrypted(headers) {
			enc, err := secrets.EncryptJSONB(headers, secrets.AADDestHeaders)
			if err != nil {
				return err
			}
			headers = []byte(enc)
			changed = true
		}
		if !changed {
			continue
		}
		if _, err := tx.Exec(ctx, `
			UPDATE destinations SET target_config=$2::jsonb, auth_config=$3::jsonb, headers=$4::jsonb
			WHERE id=$1::uuid
		`, r.id, string(target), string(auth), string(headers)); err != nil {
			return err
		}
		nDst++
	}

	// --- organizations smtp_config ---
	type orgRow struct{ id, smtp string }
	orows, err := tx.Query(ctx, `
		SELECT id::text, COALESCE(smtp_config::text,'{}') FROM organizations FOR UPDATE
	`)
	if err != nil {
		return err
	}
	var orgs []orgRow
	for orows.Next() {
		var r orgRow
		if err := orows.Scan(&r.id, &r.smtp); err != nil {
			orows.Close()
			return err
		}
		orgs = append(orgs, r)
	}
	orows.Close()
	if orows.Err() != nil {
		return orows.Err()
	}
	nOrg := 0
	for _, r := range orgs {
		raw := []byte(r.smtp)
		if secrets.IsJSONBEncrypted(raw) {
			continue
		}
		// Only encrypt non-empty configs; keep clean {} plaintext so new orgs
		// don't need a row rewrite until they save SMTP settings.
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		if len(m) == 0 {
			continue
		}
		enc, err := secrets.EncryptJSONB(raw, secrets.AADOrgSMTP)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE organizations SET smtp_config=$2::jsonb WHERE id=$1::uuid`, r.id, enc); err != nil {
			return err
		}
		nOrg++
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if nSrc+nDst+nOrg > 0 {
		log.Printf("secrets at rest: encrypted %d source(s), %d destination(s), %d org smtp config(s)", nSrc, nDst, nOrg)
	}
	return nil
}
