-- 000012_pubsub_destination.up.sql — allow the pubsub connector type.
-- Extends the destination_type whitelist; existing rows are unaffected.
-- Safe re-run (transactional DDL). Rollback: 000012_pubsub_destination.down.sql.

ALTER TABLE destinations DROP CONSTRAINT IF EXISTS destinations_destination_type_check;
ALTER TABLE destinations ADD CONSTRAINT destinations_destination_type_check CHECK (
  destination_type IN ('http','tunnel','redis','nats','kafka','rabbitmq','mqtt',
    'postgres','mysql','mongo','s3','minio','slack','discord','email','sqs','pubsub')
);
