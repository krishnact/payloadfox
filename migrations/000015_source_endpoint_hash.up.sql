-- 000015_source_endpoint_hash.up.sql — blind index for encrypted source
-- endpoint keys. endpoint_key becomes TEXT (stores enc:v1 ciphertext); lookups
-- by ingest URL use the deterministic SHA-256 hash column instead.
ALTER TABLE sources ALTER COLUMN endpoint_key TYPE TEXT;
ALTER TABLE sources ADD COLUMN IF NOT EXISTS endpoint_key_hash TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS idx_sources_endpoint_key_hash
  ON sources (endpoint_key_hash) WHERE endpoint_key_hash IS NOT NULL;
