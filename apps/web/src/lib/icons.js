// Inline SVG icon registry. No icon packages or external requests: every mark
// is a handful of strokes drawn on a 24×24 grid, tinted by `color` when used
// as a product badge. Keys cover connectors, node types, and UI chrome.
const stroke = (inner) =>
	`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${inner}</svg>`;

export const ICONS = {
	// connectors / products
	http: { label: 'HTTP / Webhook', color: '#2b5fa3', svg: stroke('<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3.2 3 14.8 0 18M12 3c-3 3.2-3 14.8 0 18"/>') },
	tunnel: { label: 'Tunnel', color: '#2b5fa3', svg: stroke('<path d="M4 20V11a8 8 0 0 1 16 0v9"/><path d="M9 20v-7a3 3 0 0 1 6 0v7"/><circle cx="12" cy="11" r="1"/>') },
	redis: { label: 'Redis Streams', color: '#b23a2c', svg: stroke('<path d="M12 4 3 8l9 4 9-4-9-4Z"/><path d="m3 12 9 4 9-4"/><path d="m3 16 9 4 9-4"/>') },
	slack: { label: 'Slack', color: '#7a3e8f', svg: stroke('<path d="M9 4v16M15 4v16M4 9h16M4 15h16" opacity=".35"/><path d="M10 6h5M9 14h5M6 10v5M14 9v5"/>') },
	discord: { label: 'Discord', color: '#4a5aa8', svg: stroke('<path d="M5 6c2.5-1.2 11.5-1.2 14 0v10c-1.5 2-3 2.7-4 3l-1-2c-1.3.4-2.7.4-4 0l-1 2c-1-.3-2.5-1-4-3V6Z"/><circle cx="9.5" cy="11.5" r="1.2"/><circle cx="14.5" cy="11.5" r="1.2"/>') },
	nats: { label: 'NATS', color: '#2b6f7f', svg: stroke('<circle cx="12" cy="12" r="2"/><path d="M7.5 7.5a6.4 6.4 0 0 0 0 9M16.5 7.5a6.4 6.4 0 0 1 0 9"/><path d="M4.5 4.5a10.6 10.6 0 0 0 0 15M19.5 4.5a10.6 10.6 0 0 1 0 15"/>') },
	kafka: { label: 'Kafka', color: '#5b6470', svg: stroke('<circle cx="12" cy="5" r="2"/><circle cx="6" cy="17" r="2"/><circle cx="18" cy="17" r="2"/><path d="M12 7v5M12 12 7 15.5M12 12l5 3.5"/>') },
	rabbitmq: { label: 'RabbitMQ', color: '#c06a1e', svg: stroke('<rect x="4" y="5" width="16" height="14" rx="2"/><path d="M4 8h16M8 5v14M12 5v14"/>') },
	mqtt: { label: 'MQTT', color: '#4a7a3a', svg: stroke('<circle cx="12" cy="18" r="1.6"/><path d="M8 14a5.7 5.7 0 0 1 8 0M5 11a10 10 0 0 1 14 0M2.5 8a14 14 0 0 1 19 0"/>') },
	postgres: { label: 'PostgreSQL', color: '#336791', svg: stroke('<ellipse cx="12" cy="6" rx="7" ry="3"/><path d="M5 6v12c0 1.7 3.1 3 7 3s7-1.3 7-3V6"/><path d="M5 12c0 1.7 3.1 3 7 3s7-1.3 7-3"/>') },
	mysql: { label: 'MySQL', color: '#0e6b8a', svg: stroke('<ellipse cx="12" cy="6" rx="7" ry="3"/><path d="M5 6v6c0 1.7 3.1 3 7 3s7-1.3 7-3V6"/><path d="M5 13v4c0 1.7 3.1 3 7 3 1.6 0 3.1-.2 4.3-.6"/><path d="M16 17c2 0 3.5 1 4 3"/>') },
	mongo: { label: 'MongoDB', color: '#3f8a3a', svg: stroke('<path d="M12 3c4 4 5 8 3.5 12.5-.4 1.3-1.3 2.4-2.5 3.1V21h-2v-2.4C9.8 17.9 8.9 16.8 8.5 15.5 7 11 8 7 12 3Z"/><path d="M12 3v18"/>') },
	s3: { label: 'Amazon S3', color: '#a8620d', svg: stroke('<path d="M6 7h12l-1.4 12H7.4L6 7Z"/><path d="M5 7h14M9 7V4h6v3"/>') },
	minio: { label: 'MinIO', color: '#9c2d27', svg: stroke('<path d="M6 7h12l-1.4 12H7.4L6 7Z"/><path d="M5 7h14M9 7V4h6v3"/><path d="M10 11v4M14 11v4"/>') },
	sqs: { label: 'Amazon SQS', color: '#b05a12', svg: stroke('<rect x="4" y="5" width="16" height="14" rx="1.5"/><path d="m4 7 8 6 8-6"/><path d="M17 16h4M19 14l2 2-2 2"/>') },
	pubsub: { label: 'Google Pub/Sub', color: '#2b6fd1', svg: stroke('<circle cx="6" cy="12" r="2.2"/><circle cx="18" cy="6" r="2.2"/><circle cx="18" cy="18" r="2.2"/><path d="m8 11 8-4M8 13l8 4"/>') },
	email: { label: 'Email (SMTP)', color: '#6a5a8f', svg: stroke('<rect x="3" y="5" width="18" height="14" rx="2"/><path d="m3 7 9 6 9-6"/><path d="M8 19h8"/>') },
	webhook: { label: 'Webhook', color: '#b23a2c', svg: stroke('<path d="M9 15a4 4 0 1 1 1.5-7.7c1-1.8 2-3 3.8-3.2"/><circle cx="16" cy="16" r="3.2"/><path d="M12 18.5 8.5 12M9.6 8l3.6 4.5"/>') },
	// workflow / source types / ui
	trigger: { label: 'Trigger', color: '#b23a2c', svg: stroke('<path d="M13 2 4 14h7l-1 8 10-13h-7l0-7Z"/>') },
	filter: { label: 'Filter', color: '#8a6310', svg: stroke('<path d="M4 5h16l-6 8v6l-4 2v-8L4 5Z"/>') },
	transform: { label: 'Transform', color: '#2b5fa3', svg: stroke('<path d="M4 8h9M4 16h5"/><path d="M7 5v6M17 12a3 3 0 1 0 0 6h3M18 9l3 3-3 3"/><circle cx="17" cy="8" r="2"/>') },
	deliver: { label: 'Deliver', color: '#276b43', svg: stroke('<path d="M21 3 10 14"/><path d="M21 3 14 21l-4-7-7-4 18-7Z"/>') },
	delay: { label: 'Delay', color: '#5e5d52', svg: stroke('<circle cx="12" cy="12" r="8.5"/><path d="M12 7v5l3.5 2"/>') },
	switch: { label: 'Switch', color: '#2b5fa3', svg: stroke('<path d="M4 12h5l4-5h7M13 12l4 5h5"/><path d="m17 4 3 3-3 3M17 14l3 3-3 3"/>') },
	// UI chrome
	overview: { label: 'Overview', color: 'currentColor', svg: stroke('<rect x="4" y="4" width="7" height="7" rx="1"/><rect x="13" y="4" width="7" height="7" rx="1"/><rect x="4" y="13" width="7" height="7" rx="1"/><rect x="13" y="13" width="7" height="7" rx="1"/>') },
	source: { label: 'Sources', color: 'currentColor', svg: stroke('<path d="M4 13h4l1.5 3h5L16 13h4"/><path d="M5 5h14l1 8v6H4v-6L5 5Z"/>') },
	destination: { label: 'Destinations', color: 'currentColor', svg: stroke('<path d="M21 3 10 14"/><path d="M21 3 14 21l-4-7-7-4 18-7Z"/>') },
	route: { label: 'Routes', color: 'currentColor', svg: stroke('<circle cx="6" cy="18" r="2.2"/><circle cx="18" cy="6" r="2.2"/><path d="M8 18h4a3 3 0 0 0 3-3V9a3 3 0 0 1 3-3"/><path d="m15 3 3 3-3 3"/>') },
	workflow: { label: 'Workflows', color: 'currentColor', svg: stroke('<rect x="3" y="4" width="6" height="5" rx="1"/><rect x="15" y="4" width="6" height="5" rx="1"/><rect x="9" y="15" width="6" height="5" rx="1"/><path d="M9 6.5h6M6 9v3h6v3M18 9v3h-3"/>') },
	events: { label: 'Events', color: 'currentColor', svg: stroke('<path d="M4 6h16M4 12h16M4 18h10"/><circle cx="19" cy="18" r="1.4"/>') },
	key: { label: 'API keys', color: 'currentColor', svg: stroke('<circle cx="8" cy="15" r="4"/><path d="m11 12 8-8M16 7l3 3M14 9l2 2"/>') },
	billing: { label: 'Billing', color: 'currentColor', svg: stroke('<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M3 10h18M7 15h4"/>') },
	settings: { label: 'Settings', color: 'currentColor', svg: stroke('<circle cx="12" cy="12" r="3"/><path d="M12 3v2.5M12 18.5V21M3 12h2.5M18.5 12H21M5.6 5.6l1.8 1.8M16.6 16.6l1.8 1.8M18.4 5.6l-1.8 1.8M7.4 16.6l-1.8 1.8"/>') },
	sun: { label: 'Light mode', color: 'currentColor', svg: stroke('<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M2 12h2M20 12h2M5 5l1.5 1.5M17.5 17.5 19 19M19 5l-1.5 1.5M6.5 17.5 5 19"/>') },
	moon: { label: 'Dark mode', color: 'currentColor', svg: stroke('<path d="M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5Z"/>') },
	copy: { label: 'Copy', color: 'currentColor', svg: stroke('<rect x="8" y="8" width="11" height="12" rx="1.5"/><path d="M5 16V5a1 1 0 0 1 1-1h9"/>') },
	check: { label: 'Copied', color: 'currentColor', svg: stroke('<path d="m4 12 5 5L20 6"/>') },
	plus: { label: 'Add', color: 'currentColor', svg: stroke('<path d="M12 5v14M5 12h14"/>') },
	close: { label: 'Remove', color: 'currentColor', svg: stroke('<path d="m6 6 12 12M18 6 6 18"/>') },
	search: { label: 'Search', color: 'currentColor', svg: stroke('<circle cx="11" cy="11" r="6.5"/><path d="m20 20-4.2-4.2"/>') },
	chevron: { label: 'Toggle', color: 'currentColor', svg: stroke('<path d="m6 9 6 6 6-6"/>') },
	trash: { label: 'Delete', color: 'currentColor', svg: stroke('<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5"/>') },
	play: { label: 'Test', color: 'currentColor', svg: stroke('<path d="M7 4v16l13-8L7 4Z"/>') },
	save: { label: 'Save', color: 'currentColor', svg: stroke('<path d="M5 3h11l3 3v15H5V3Z"/><path d="M8 3v6h8V3M8 21v-8h8v8"/>') },
	lock: { label: 'Auth', color: 'currentColor', svg: stroke('<rect x="5" y="11" width="14" height="9" rx="1.5"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>') },
	globe: { label: 'Network', color: 'currentColor', svg: stroke('<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3.2 3 14.8 0 18M12 3c-3 3.2-3 14.8 0 18"/>') },
	link: { label: 'Link', color: 'currentColor', svg: stroke('<path d="M10 14a4 4 0 0 0 5.7 0l3-3A4 4 0 0 0 13 5.3l-1.2 1.2"/><path d="M14 10a4 4 0 0 0-5.7 0l-3 3A4 4 0 0 0 11 18.7l1.2-1.2"/>') },
	bolt: { label: 'Method', color: 'currentColor', svg: stroke('<path d="M13 2 4 14h7l-1 8 10-13h-7l0-7Z"/>') },
	ship: { label: 'Tunnel agent', color: 'currentColor', svg: stroke('<path d="M4 20V11a8 8 0 0 1 16 0v9"/><path d="M9 20v-7a3 3 0 0 1 6 0v7"/>') }
};

export function iconMeta(name) {
	return ICONS[name] || ICONS.webhook;
}

export const CONNECTOR_TYPES = [
	'http', 'tunnel', 'slack', 'kafka', 'redis', 'nats', 'rabbitmq', 'postgres', 'mysql',
	'mongo', 'mqtt', 'discord', 'email', 's3', 'minio', 'sqs', 'pubsub'
];

export const SOURCE_TYPES = [
	{ value: 'webhook', label: 'Webhook', hint: 'Generic provider callback (Midtrans, Stripe, custom).' },
	{ value: 'rest', label: 'REST API', hint: 'HTTP clients posting JSON directly.' },
	{ value: 'sdk', label: 'SDK', hint: 'Events sent from a PayloadFox SDK.' },
	{ value: 'internal', label: 'Internal service', hint: 'First-party backend event.' },
	{ value: 'scheduled', label: 'Scheduled', hint: 'Cron / periodic emitter.' }
];
