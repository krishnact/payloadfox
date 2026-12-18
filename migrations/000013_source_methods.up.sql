-- 000013_source_methods.up.sql — configurable allowed HTTP methods per source.
-- Empty array means "accept any method"; the ingest route itself accepts every
-- method so webhooks from providers that use GET/PUT/etc. work without a proxy.
ALTER TABLE sources ADD COLUMN IF NOT EXISTS allowed_methods JSONB NOT NULL DEFAULT '[]';
