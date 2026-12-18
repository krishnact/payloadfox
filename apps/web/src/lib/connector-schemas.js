// Interactive per-product destination schemas, mirrored from
// internal/connector/*.go and docs/connectors.md. Each field maps 1:1 to a
// key inside destination target_config (or auth_config for bearer).
// Types: text, password, number, url, select, textarea, checkbox, template.

export const CONNECTORS = {
	http: {
		label: 'HTTP / Webhook',
		category: 'Direct',
		description: 'POST JSON to an HTTPS endpoint. Private IPs are blocked unless reached through a tunnel.',
		fields: [
			{ key: 'url', label: 'Endpoint URL', type: 'url', placeholder: 'https://api.example.com/webhooks/payments', required: true, help: 'Templates like {{event_type}} are allowed in the path.' }
		]
	},
	tunnel: {
		label: 'Tunnel',
		category: 'Private network',
		description: 'Deliver to a service alias inside your private network via a connected tunnel agent.',
		fields: [
			{ key: 'service', label: 'Service alias', type: 'tunnel-service', required: true, help: 'Alias registered on a tunnel agent (Tunnel agents → Service allowlist).' }
		]
	},
	slack: {
		label: 'Slack',
		category: 'Chat',
		description: 'Post incoming-webhook messages to a Slack channel.',
		fields: [
			{ key: 'webhook_url', label: 'Incoming webhook URL', type: 'url', placeholder: 'https://hooks.slack.com/services/T.../B.../...', required: true }
		]
	},
	discord: {
		label: 'Discord',
		category: 'Chat',
		description: 'Send a message through a Discord channel webhook.',
		fields: [
			{ key: 'webhook_url', label: 'Webhook URL', type: 'url', placeholder: 'https://discord.com/api/webhooks/...', required: true },
			{ key: 'content', label: 'Message template', type: 'template', placeholder: 'New event {{event_type}}', help: 'Optional. When empty the event payload is sent as JSON.' },
			{ key: 'username', label: 'Override username', type: 'text', placeholder: 'PayloadFox' }
		]
	},
	kafka: {
		label: 'Kafka',
		category: 'Streaming',
		description: 'Produce with AllISR acks to a topic; brokers is a comma-separated seed list.',
		fields: [
			{ key: 'brokers', label: 'Seed brokers', type: 'text', placeholder: 'broker1:9092,broker2:9092', required: true },
			{ key: 'topic', label: 'Topic', type: 'template', placeholder: 'events.{{event_type}}', required: true },
			{ key: 'mechanism', label: 'SASL mechanism', type: 'select', options: [
				{ value: '', label: 'None (no SASL)' },
				{ value: 'plain', label: 'PLAIN' },
				{ value: 'scram-sha-256', label: 'SCRAM-SHA-256' },
				{ value: 'scram-sha-512', label: 'SCRAM-SHA-512' }
			] },
			{ key: 'username', label: 'Username', type: 'text', placeholder: 'optional when no SASL' },
			{ key: 'password', label: 'Password', type: 'password' }
		]
	},
	redis: {
		label: 'Redis Streams',
		category: 'Streaming',
		description: 'XADD each delivery into a Redis Stream, optionally capping length.',
		fields: [
			{ key: 'addr', label: 'Address', type: 'text', placeholder: 'redis:6379', required: true },
			{ key: 'stream', label: 'Stream key', type: 'template', placeholder: 'events:{{event_type}}', required: true },
			{ key: 'username', label: 'Username', type: 'text', placeholder: 'optional (Redis 6 ACL)' },
			{ key: 'password', label: 'Password', type: 'password' },
			{ key: 'db', label: 'Database', type: 'number', placeholder: '0' },
			{ key: 'maxlen', label: 'Max length (MAXLEN ~)', type: 'number', placeholder: 'optional' }
		]
	},
	nats: {
		label: 'NATS',
		category: 'Streaming',
		description: 'Core NATS publish to a subject; subject supports event templates.',
		fields: [
			{ key: 'url', label: 'Server URL', type: 'text', placeholder: 'nats://nats:4222', required: true },
			{ key: 'subject', label: 'Subject', type: 'template', placeholder: 'events.{{event_type}}', required: true },
			{ key: 'username', label: 'Username', type: 'text' },
			{ key: 'password', label: 'Password', type: 'password' },
			{ key: 'token', label: 'Token', type: 'password', help: 'Alternative to username/password.' }
		]
	},
	rabbitmq: {
		label: 'RabbitMQ',
		category: 'Streaming',
		description: 'Publish to an exchange with a routing key; can declare and bind the queue.',
		fields: [
			{ key: 'url', label: 'AMQP URL', type: 'text', placeholder: 'amqp://user:pass@rabbitmq:5672/', required: true },
			{ key: 'exchange', label: 'Exchange', type: 'text', placeholder: 'events', required: true },
			{ key: 'routing_key', label: 'Routing key', type: 'template', placeholder: '{{event_type}}', required: true },
			{ key: 'declare_queue', label: 'Declare + bind queue automatically', type: 'checkbox' }
		]
	},
	mqtt: {
		label: 'MQTT',
		category: 'Streaming',
		description: 'Publish to an MQTT broker over tcp:// or mqtt://.',
		fields: [
			{ key: 'url', label: 'Broker URL', type: 'text', placeholder: 'tcp://broker:1883', required: true },
			{ key: 'topic', label: 'Topic', type: 'template', placeholder: 'events/{{event_type}}', required: true },
			{ key: 'qos', label: 'QoS', type: 'select', options: [
				{ value: '0', label: '0 — at most once' },
				{ value: '1', label: '1 — at least once (default)' },
				{ value: '2', label: '2 — exactly once' }
			] },
			{ key: 'retained', label: 'Retain message', type: 'checkbox' },
			{ key: 'client_id', label: 'Client ID', type: 'text', placeholder: 'optional' },
			{ key: 'username', label: 'Username', type: 'text' },
			{ key: 'password', label: 'Password', type: 'password' }
		]
	},
	postgres: {
		label: 'PostgreSQL',
		category: 'Database',
		description: 'Insert rows into a table you provision (columns: id, event_type, payload, received_at).',
		fields: [
			{ key: 'conn', label: 'Connection string', type: 'password', placeholder: 'postgres://user:pass@host:5432/db?sslmode=require', required: true },
			{ key: 'schema', label: 'Schema', type: 'text', placeholder: 'public' },
			{ key: 'table', label: 'Table', type: 'template', placeholder: 'events', required: true }
		]
	},
	mysql: {
		label: 'MySQL',
		category: 'Database',
		description: 'Upsert rows by event id into a fixed-schema table.',
		fields: [
			{ key: 'dsn', label: 'DSN', type: 'password', placeholder: 'user:pass@tcp(host:3306)/db?parseTime=true', required: true },
			{ key: 'table', label: 'Table', type: 'template', placeholder: 'events', required: true }
		]
	},
	mongo: {
		label: 'MongoDB',
		category: 'Database',
		description: 'Upsert a document keyed by event id — replays stay idempotent.',
		fields: [
			{ key: 'uri', label: 'Mongo URI', type: 'password', placeholder: 'mongodb://user:pass@host:27017/?authSource=admin', required: true },
			{ key: 'db', label: 'Database', type: 'text', placeholder: 'payloadfox', required: true },
			{ key: 'collection', label: 'Collection', type: 'text', placeholder: 'events', required: true }
		]
	},
	email: {
		label: 'Email (SMTP)',
		category: 'Messaging',
		description: 'Send a plain-text notification email through your SMTP server.',
		fields: [
			{ key: 'host', label: 'SMTP host', type: 'text', placeholder: 'smtp.example.com', required: true },
			{ key: 'port', label: 'Port', type: 'number', placeholder: '587', help: '25, 465 (SSL) or 587 (STARTTLS).' },
			{ key: 'encryption', label: 'Encryption', type: 'select', options: [
				{ value: 'none', label: 'None (plain)' },
				{ value: 'starttls', label: 'STARTTLS (587)' },
				{ value: 'ssl', label: 'Implicit TLS / SSL (465)' }
			] },
			{ key: 'from', label: 'From address', type: 'text', placeholder: 'events@example.com', required: true },
			{ key: 'to', label: 'To address(es)', type: 'text', placeholder: 'ops@example.com, billing@example.com', help: 'Comma-separated addresses.', required: true },
			{ key: 'subject', label: 'Subject template', type: 'template', placeholder: 'PayloadFox {{event_type}} {{event_id}}' },
			{ key: 'username', label: 'SMTP username', type: 'text' },
			{ key: 'password', label: 'SMTP password', type: 'password' }
		]
	},
	s3: {
		label: 'Amazon S3',
		category: 'Object storage',
		description: 'SigV4 PUT Object to an S3 bucket with a templated object key.',
		fields: [
			{ key: 'bucket', label: 'Bucket', type: 'text', placeholder: 'my-events-bucket', required: true },
			{ key: 'key', label: 'Object key template', type: 'template', placeholder: 'events/{{event_type}}/{{event_id}}.json', required: true },
			{ key: 'endpoint', label: 'Endpoint override', type: 'url', placeholder: 'optional — AWS default when empty' },
			{ key: 'access_key_id', label: 'Access key ID', type: 'text', required: true },
			{ key: 'secret_access_key', label: 'Secret access key', type: 'password', required: true }
		]
	},
	minio: {
		label: 'MinIO',
		category: 'Object storage',
		description: 'S3-compatible PUT to a MinIO bucket (set the endpoint).',
		fields: [
			{ key: 'endpoint', label: 'MinIO endpoint', type: 'url', placeholder: 'http://minio:9000', required: true },
			{ key: 'bucket', label: 'Bucket', type: 'text', placeholder: 'events', required: true },
			{ key: 'key', label: 'Object key template', type: 'template', placeholder: 'events/{{event_type}}/{{event_id}}.json', required: true },
			{ key: 'access_key_id', label: 'Access key ID', type: 'text', required: true },
			{ key: 'secret_access_key', label: 'Secret access key', type: 'password', required: true }
		]
	},
	sqs: {
		label: 'Amazon SQS',
		category: 'Queue',
		description: 'SigV4 SendMessage to an SQS queue (FIFO attributes supported).',
		fields: [
			{ key: 'queue_url', label: 'Queue URL', type: 'url', placeholder: 'https://sqs.us-east-1.amazonaws.com/123456789012/events', required: true },
			{ key: 'region', label: 'Region', type: 'text', placeholder: 'derived from queue URL when empty' },
			{ key: 'access_key_id', label: 'Access key ID', type: 'text', required: true },
			{ key: 'secret_access_key', label: 'Secret access key', type: 'password', required: true },
			{ key: 'endpoint', label: 'Endpoint override', type: 'url', placeholder: 'http://localstack:4566 (optional)' },
			{ key: 'message_group_id', label: 'Message group ID (FIFO)', type: 'template', placeholder: 'optional' },
			{ key: 'message_deduplication_id', label: 'Deduplication ID (FIFO)', type: 'template', placeholder: 'optional' }
		]
	},
	pubsub: {
		label: 'Google Pub/Sub',
		category: 'Queue',
		description: 'Publish over REST with a service-account JWT (no SDK required).',
		fields: [
			{ key: 'project', label: 'GCP project ID', type: 'text', placeholder: 'my-project', required: true },
			{ key: 'topic', label: 'Topic', type: 'template', placeholder: 'events-{{event_type}}', required: true },
			{ key: 'credentials_json', label: 'Service account key (JSON)', type: 'textarea', placeholder: '{ "type": "service_account", "client_email": "...", "private_key": "..." }', required: true, help: 'Paste the JSON key file contents. Stored encrypted with the destination config.' }
		]
	}
};

export const CONNECTOR_CATEGORIES = ['Direct', 'Chat', 'Streaming', 'Database', 'Queue', 'Object storage', 'Messaging', 'Private network'];

export function emptyTarget(type) {
	const schema = CONNECTORS[type];
	const t = {};
	if (!schema) return t;
	for (const f of schema.fields) {
		if (f.type === 'checkbox') t[f.key] = type === 'rabbitmq' && f.key === 'declare_queue' ? true : false;
		else if (f.type === 'select') t[f.key] = f.options?.[0]?.value ?? '';
	}
	return t;
}

export const WORKFLOW_NODE_TYPES = [
	{ type: 'filter', label: 'Filter', hint: 'Continue only when conditions match' },
	{ type: 'transform', label: 'Transform', hint: 'Rename, set, redact or convert fields' },
	{ type: 'deliver', label: 'Deliver', hint: 'Send the working payload to a destination' },
	{ type: 'delay', label: 'Delay', hint: 'Pause the execution (up to 7 days)' },
	{ type: 'switch', label: 'Switch', hint: 'Route by case branches' }
];

export const OPERATORS = [
	{ value: 'equals', label: 'equals', hint: 'Exact match (numbers compare numerically)' },
	{ value: 'not_equals', label: 'does not equal', hint: 'Anything except the value' },
	{ value: 'contains', label: 'contains', hint: 'Text includes this substring' },
	{ value: 'starts_with', label: 'starts with', hint: 'Text starts with the value' },
	{ value: 'ends_with', label: 'ends with', hint: 'Text ends with the value' },
	{ value: 'gt', label: 'greater than', hint: 'Numeric greater-than comparison' },
	{ value: 'gte', label: 'greater or equal', hint: 'Numeric >= comparison' },
	{ value: 'lt', label: 'less than', hint: 'Numeric less-than comparison' },
	{ value: 'lte', label: 'less or equal', hint: 'Numeric <= comparison' },
	{ value: 'in', label: 'is one of', hint: 'Comma-separated list of accepted values' },
	{ value: 'regex', label: 'matches regex', hint: 'Regular expression match' },
	{ value: 'exists', label: 'field exists', hint: 'True when the field is present (no value needed)' },
	{ value: 'not_exists', label: 'field does not exist', hint: 'True when the field is missing' }
];

export const FIELD_SUGGESTIONS = [
	'event_type', 'subject', 'source', 'data.order_id', 'data.status', 'data.transaction_status',
	'data.gross_amount', 'data.currency', 'data.id'
];

export const TRANSFORM_OPS = [
	{ value: 'set', label: 'Set value', fields: ['field', 'value'] },
	{ value: 'rename', label: 'Rename field', fields: ['from', 'to'] },
	{ value: 'remove', label: 'Remove field', fields: ['field'] },
	{ value: 'extract', label: 'Copy field', fields: ['from', 'to'] },
	{ value: 'redact', label: 'Redact field', fields: ['field'] },
	{ value: 'convert', label: 'Convert type', fields: ['field', 'to'], toOptions: ['string', 'number', 'boolean'] },
	{ value: 'map', label: 'Map values', fields: ['field', 'mapping', 'default'] },
	{ value: 'merge', label: 'Merge objects', fields: ['fields', 'to'] },
	{ value: 'header', label: 'Add header', fields: ['name', 'value'] }
];
