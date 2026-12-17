-- 000007_mongo_destination.down.sql — Rollback for 000007_mongo_destination.up.sql.
-- Fails if mongo destinations exist; delete them first.

ALTER TABLE destinations DROP CONSTRAINT IF EXISTS destinations_destination_type_check;
ALTER TABLE destinations ADD CONSTRAINT destinations_destination_type_check CHECK (
  destination_type IN ('http','tunnel','redis','nats','kafka','rabbitmq','mqtt',
    'postgres','mysql','s3','minio','slack','discord','email')
);
