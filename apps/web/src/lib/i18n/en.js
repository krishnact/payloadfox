// English marketing dictionary. Keys are dotted-path friendly:
// nested objects here are flattened by t(dict, 'hero.title') in index.js.
// Keep id.js key-for-key identical (src/lib/i18n/i18n.test.js enforces it).
export default {
	meta: {
		title: 'PayloadFox — connect everything, route anywhere'
	},
	nav: {
		login: 'Log in',
		get_started: 'Get started',
		pricing: 'Pricing',
		docs: 'Docs',
		language: 'Language'
	},
	footer: {
		tagline: 'PayloadFox — connect everything, route anywhere.'
	},
	hero: {
		kicker: 'Universal event gateway',
		title: 'Every event finds its track.',
		lead: 'PayloadFox takes one webhook in, and routes it to every destination that should see it — HTTP, Slack, Kafka, your own database, or a service sitting behind no public port at all. Durable, retried, and replayable, down to the attempt.',
		cta_primary: 'Start a board',
		cta_secondary: 'See how it routes',
		board_label: 'live routing demonstration, synthetic data',
		board_kicker: 'Signal board',
		board_badge: 'synthetic traffic',
		event_received: 'event received',
		delivered: 'delivered',
		retrying: 'retrying',
		dead_letter: 'dead letter'
	},
	how: {
		kicker: 'How it routes',
		title: 'Three moves, every time.',
		step1_title: 'Ingest',
		step1_body:
			'A source posts raw JSON. PayloadFox verifies its signature, stores the untouched body in one transaction with an outbox row, and answers 202 before anything downstream runs.',
		step2_title: 'Route',
		step2_body:
			'Routes match on type, subject, or payload — fan-out, conditional, or filtered — and resolve every enabled destination independently. One broken destination never blocks another.',
		step3_title: 'Deliver',
		step3_body:
			'Each delivery retries with backoff and jitter, lands in a dead letter queue on exhaustion, and stays replayable — single, batched, or by time range — for as long as retention allows.'
	},
	tunnel: {
		kicker: 'The private track',
		title: 'Reach inside the network, without opening it up.',
		lead: "Most gateways need your destination to be publicly reachable. PayloadFox's tunnel agent runs inside your network, dials out over TLS, and holds a persistent mTLS stream — no inbound port, ever. It can only reach the service aliases you explicitly registered; arbitrary TCP is refused.",
		fact1: 'Outbound-only connection — nothing listens on your side.',
		fact2: 'Per-service allowlist, not network-wide access.',
		fact3: 'Certificates revoke instantly; a dropped agent reconnects on its own.',
		cloud_router: 'cloud router',
		stream_label: 'outbound TLS · mTLS stream',
		your_network: 'your network',
		refused: 'arbitrary tcp — refused'
	},
	connectors: {
		kicker: 'Destinations',
		title: 'Sixteen ways out, one way in.'
	},
	final_cta: {
		title: 'Your first event is one request away.',
		lead: 'No credit card. A production environment is waiting the moment you sign up.',
		button: 'Start a board →'
	},
	login: {
		kicker: 'Signal clear',
		title: 'Log in',
		lead: 'Route events into the board.',
		email: 'Email',
		password: 'Password',
		submit: 'Log in',
		busy: 'Signing in…',
		switch: 'No account yet?',
		switch_link: 'Start a new board →'
	},
	signup: {
		kicker: 'New board',
		title: 'Create your account',
		lead: 'One signup sets up your organization, a default project, and a production environment — ready to take your first event.',
		name: 'Your name',
		org: 'Organization name',
		email: 'Work email',
		password: 'Password',
		password_hint: 'At least 8 characters.',
		submit: 'Create account',
		busy: 'Creating…',
		switch: 'Already have a board?',
		switch_link: 'Log in →'
	},
	accept_invite: {
		kicker: 'Join a board',
		title: 'Accept your invite',
		lead: "If you don't have an account yet, set a name and password now — otherwise just confirm.",
		token: 'Invite token',
		name: 'Name (new account only)',
		password: 'Password (new account only)',
		submit: 'Join',
		busy: 'Joining…'
	}
};
