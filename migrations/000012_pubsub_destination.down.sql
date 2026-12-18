-- 000012_pubsub_destination.down.sql — Rollback for 000012_pubsub_destination.up.sql.
-- Fails if pubsub destinations exist; delete them first.

ALTER TABLE destinations DROP CONSTRAINT IF EXISTS destinations_destination_type_check;
ALTER TABLE destinations ADD CONSTRAINT destinations_destination_type_check CHECK (
  destination_type IN ('http','tunnel','redis','nats','kafka','rabbitmq','mqtt',
    'postgres','mysql','mongo','s3','minio','slack','discord','email','sqs')
);
