DROP INDEX IF EXISTS idx_sources_endpoint_key_hash;
ALTER TABLE sources DROP COLUMN IF EXISTS endpoint_key_hash;
ALTER TABLE sources ALTER COLUMN endpoint_key TYPE VARCHAR(100);
