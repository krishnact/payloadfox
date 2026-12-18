<script>
	let { data } = $props();

	const copy = {
		en: {
			title: 'Documentation — PayloadFox',
			description:
				'PayloadFox documentation: quickstart, ingestion contract, 16 connectors, the mTLS tunnel, SDKs and delivery guarantees.',
			kicker: 'DOCUMENTATION · SHEET 12',
			heading: 'Run PayloadFox in one sitting.',
			lead: 'Quickstart, the ingestion contract, every connector, the tunnel and the SDKs. Everything here works on the open-source edition — and on payloadfox.com with the same API.',
			toc: [
				{ id: 'quickstart', label: 'Quickstart' },
				{ id: 'send', label: 'Send an event' },
				{ id: 'connectors', label: 'Connectors' },
				{ id: 'tunnel', label: 'Tunnel' },
				{ id: 'sdks', label: 'SDKs' },
				{ id: 'guarantees', label: 'Guarantees' }
			],
			quickTitle: 'Quickstart',
			quickBody:
				'Self-host with Docker Compose — Postgres, Redis, migrations, API, worker, scheduler, tunnel gateway and dashboard come up together. One command brings the whole exchange online:',
			quickCode: `git clone https://github.com/stacklab-cs/payloadfox && cd payloadfox
docker compose up -d --build

#  dashboard  →  http://localhost:3000   (sign up; an org + project + env are bootstrapped)
#  api        →  http://localhost:8080   (/healthz, /readyz)
#  tunnel     →  localhost:8443          (agents dial this)`,
			quickNote:
				'On the managed service the dashboard is payloadfox.com, the API is https://api.payloadfox.com and the tunnel gateway is tunnel.payloadfox.com:8443.',
			quickCallout:
				'The default EDITION=oss has no event quota, no expiry and no phone-home. Set EDITION=cloud only if you want metered plans.',
			sendTitle: 'Send an event',
			sendBody:
				'Every source has its own ingest URL. POST (or any method you allow on the source) a JSON body to it — the event is stored together with an outbox row in one transaction before the 202 answer:',
			sendCode: `curl -X POST https://api.payloadfox.com/v1/sources/<endpoint_key>/events \\
  -H 'Content-Type: application/json' \\
  -H 'X-PayloadFox-Event-Type: payment.settlement' \\
  -H 'Idempotency-Key: pay-1' \\
  -d '{"order_id":"ORDER-123"}'

# → 202 {"success":true,"event_id":"…","status":"accepted"}`,
			sendBullets: [
				'Idempotency: send Idempotency-Key (or let PayloadFox derive one from source + external event id); duplicates return the original event id.',
				'Caller auth per source: shared header secret, Bearer token or HTTP Basic — checked before the body is parsed.',
				'Provider signatures: HMAC-SHA256/512 and Midtrans SHA512 signature_key are verified against the raw body.',
				'Bodyless requests fall back to query and form fields; device-id and event headers are kept with the event.'
			],
			connTitle: 'Connectors',
			connBody:
				'Routes fan out to 16 destination types. Each destination fails independently — one broken sink never blocks or delays another:',
			connectors: [
				['HTTP', 'POST/PUT JSON or form, retry policy, optional transform'],
				['Tunnel', 'Deliver into a private network through an outbound-only mTLS agent'],
				['Slack', 'Incoming webhook POST with templated message'],
				['Kafka', 'Producer with SASL and templated key/value'],
				['Redis Streams', 'XADD into a stream'],
				['NATS', 'Publish with subject templates'],
				['RabbitMQ', 'Publish to a queue or exchange with routing key'],
				['Postgres', 'Fixed-schema row insert'],
				['MySQL', 'Idempotent upsert on event id'],
				['MongoDB', 'Upsert document keyed by event id'],
				['MQTT', 'QoS 1 default topic templates'],
				['Discord', 'Webhook message with templated content'],
				['Email', 'SMTP with STARTTLS/SSL and a subject template'],
				['S3 / MinIO', 'SigV4 PUT object with key template'],
				['Amazon SQS', 'SQS-compatible endpoint with SigV4'],
				['Google Pub/Sub', 'Publish with topic and attribute templates']
			],
			connNote: 'Read docs/connectors.md for the configuration reference and recipes for every connector.',
			tunnelTitle: 'Tunnel into private networks',
			tunnelBody:
				'The tunnel agent runs inside your network, opens one outbound mTLS stream to PayloadFox and forwards only the service aliases you registered. No inbound port is ever opened; arbitrary TCP is refused.',
			tunnelSteps: [
				'Dashboard → Tunnel agents → Register agent. Copy the one-time token (pft_…).',
				'Run the agent next to your private service (Docker image ghcr.io/stacklab-cs/payloadfox-agent):',
				'Register a service alias (name + host:port + protocol http/https) for that agent.',
				'Create a destination of type tunnel with target_config {"agent":"<public_id>","service":"<alias>"} and route events to it.'
			],
			tunnelCode: `docker run -d --restart unless-stopped \\
  -e PAYLOADFOX_AGENT_TOKEN=pft_… \\
  -e PAYLOADFOX_SERVER=https://api.payloadfox.com \\
  ghcr.io/stacklab-cs/payloadfox-agent`,
			sdkTitle: 'SDKs',
			sdkBody: 'Thin clients for the management API and event ingestion live in the repository:',
			sdks: [
				['Go', 'packages/sdk-go — go get github.com/stacklab-cs/payloadfox/packages/sdk-go'],
				['Node.js', 'packages/sdk-node — npm install, ESM + CJS'],
				['PHP', 'packages/sdk-php — composer-ready client'],
				['Python', 'packages/sdk-python — pyproject-based package']
			],
			guarTitle: 'Guarantees and limits',
			guardBullets: [
				'At-least-once delivery: exponential backoff with jitter, configurable max attempts and max duration; exhausted retries go to the dead-letter queue.',
				'Replay: single delivery, batch, time range or filter — for as long as retention allows. Expired payloads cannot be replayed, and the dashboard says so.',
				'Ordering: route fan-out runs in parallel or sequentially (execution_order); a permanent failure in a sequential route cancels the rest.',
				'Retention is per-table and plan-governed on the managed service; live deliveries and unpublished outbox rows are never purged.',
				'Secrets at rest: destination credentials, source secrets and SMTP passwords are encrypted with AES-256-GCM; sessions and API keys are stored only as SHA-256 hashes.',
				'Isolation: every query and job is scoped to organization → project → environment. No telemetry — an instance talks only to what you configure.'
			],
			backTop: 'Back to top',
			ctaTitle: 'Ready to send your first event?',
			ctaButton: 'Start a board →',
			ctaLink: 'Read the source on GitHub ↗'
		},
		id: {
			title: 'Dokumentasi — PayloadFox',
			description:
				'Dokumentasi PayloadFox: quickstart, kontrak ingestion, 16 konektor, tunnel mTLS, SDK, dan jaminan pengiriman.',
			kicker: 'DOKUMENTASI · LEMBAR 12',
			heading: 'Jalankan PayloadFox dalam sekali duduk.',
			lead: 'Quickstart, kontrak ingestion, semua konektor, tunnel, dan SDK. Semuanya berjalan di edisi open-source — dan di payloadfox.com dengan API yang sama.',
			toc: [
				{ id: 'quickstart', label: 'Quickstart' },
				{ id: 'send', label: 'Kirim event' },
				{ id: 'connectors', label: 'Konektor' },
				{ id: 'tunnel', label: 'Tunnel' },
				{ id: 'sdks', label: 'SDK' },
				{ id: 'guarantees', label: 'Jaminan' }
			],
			quickTitle: 'Quickstart',
			quickBody:
				'Self-host dengan Docker Compose — Postgres, Redis, migrasi, API, worker, scheduler, gateway tunnel, dan dashboard naik bersamaan. Satu perintah menyalakan seluruh exchange:',
			quickCode: `git clone https://github.com/stacklab-cs/payloadfox && cd payloadfox
docker compose up -d --build

#  dashboard  →  http://localhost:3000   (daftar; org + project + env langsung dibuat)
#  api        →  http://localhost:8080   (/healthz, /readyz)
#  tunnel     →  localhost:8443          (agent dial ke sini)`,
			quickNote:
				'Di layanan managed, dashboard ada di payloadfox.com, API di https://api.payloadfox.com, dan gateway tunnel di tunnel.payloadfox.com:8443.',
			quickCallout:
				'EDITION=oss bawaan tidak punya kuota event, tanpa kedaluwarsa, tanpa phone-home. Set EDITION=cloud hanya jika Anda ingin paket berbayar.',
			sendTitle: 'Kirim event',
			sendBody:
				'Setiap source punya URL ingest sendiri. POST (atau method apa pun yang diizinkan pada source) body JSON ke sana — event disimpan bersama baris outbox dalam satu transaksi sebelum balasan 202:',
			sendCode: `curl -X POST https://api.payloadfox.com/v1/sources/<endpoint_key>/events \\
  -H 'Content-Type: application/json' \\
  -H 'X-PayloadFox-Event-Type: payment.settlement' \\
  -H 'Idempotency-Key: pay-1' \\
  -d '{"order_id":"ORDER-123"}'

# → 202 {"success":true,"event_id":"…","status":"accepted"}`,
			sendBullets: [
				'Idempotensi: kirim Idempotency-Key (atau biarkan PayloadFox menurunkannya dari source + external event id); duplikat mengembalikan event id yang sama.',
				'Auth pemanggil per source: shared header secret, Bearer token, atau HTTP Basic — diperiksa sebelum body diparse.',
				'Signature provider: HMAC-SHA256/512 dan Midtrans SHA512 signature_key diverifikasi terhadap raw body.',
				'Request tanpa body jatuh ke query dan form field; header device-id dan event disimpan bersama event.'
			],
			connTitle: 'Konektor',
			connBody:
				'Route mem-fan-out ke 16 tipe destination. Setiap destination gagal sendiri-sendiri — satu tujuan rusak tidak pernah memblokir atau memperlambat yang lain:',
			connectors: [
				['HTTP', 'POST/PUT JSON atau form, retry policy, transform opsional'],
				['Tunnel', 'Kirim ke jaringan privat lewat agent mTLS outbound-only'],
				['Slack', 'POST incoming webhook dengan pesan bertemplat'],
				['Kafka', 'Producer dengan SASL dan key/value bertemplat'],
				['Redis Streams', 'XADD ke stream'],
				['NATS', 'Publish dengan template subject'],
				['RabbitMQ', 'Publish ke queue atau exchange dengan routing key'],
				['Postgres', 'Insert baris dengan skema tetap'],
				['MySQL', 'Upsert idempoten berdasarkan event id'],
				['MongoDB', 'Upsert dokumen berkunci event id'],
				['MQTT', 'Default QoS 1, template topik'],
				['Discord', 'Pesan webhook dengan konten bertemplat'],
				['Email', 'SMTP STARTTLS/SSL dengan template subjek'],
				['S3 / MinIO', 'PUT object SigV4 dengan template key'],
				['Amazon SQS', 'Endpoint kompatibel SQS dengan SigV4'],
				['Google Pub/Sub', 'Publish dengan template topik dan atribut']
			],
			connNote: 'Lihat docs/connectors.md untuk referensi konfigurasi dan resep tiap konektor.',
			tunnelTitle: 'Tunnel ke jaringan privat',
			tunnelBody:
				'Agent tunnel berjalan di dalam jaringan Anda, membuka satu koneksi mTLS keluar ke PayloadFox dan hanya meneruskan alias layanan yang Anda daftarkan. Tidak ada port masuk yang dibuka; TCP sembarang ditolak.',
			tunnelSteps: [
				'Dashboard → Tunnel agents → Register agent. Salin token sekali pakai (pft_…).',
				'Jalankan agent di sebelah layanan privat Anda (image Docker ghcr.io/stacklab-cs/payloadfox-agent):',
				'Daftarkan alias layanan (nama + host:port + protokol http/https) untuk agent tersebut.',
				'Buat destination bertipe tunnel dengan target_config {"agent":"<public_id>","service":"<alias>"} dan arahkan route ke sana.'
			],
			tunnelCode: `docker run -d --restart unless-stopped \\
  -e PAYLOADFOX_AGENT_TOKEN=pft_… \\
  -e PAYLOADFOX_SERVER=https://api.payloadfox.com \\
  ghcr.io/stacklab-cs/payloadfox-agent`,
			sdkTitle: 'SDK',
			sdkBody: 'Klien tipis untuk management API dan ingestion event tersedia di repositori:',
			sdks: [
				['Go', 'packages/sdk-go — go get github.com/stacklab-cs/payloadfox/packages/sdk-go'],
				['Node.js', 'packages/sdk-node — npm install, ESM + CJS'],
				['PHP', 'packages/sdk-php — klien siap composer'],
				['Python', 'packages/sdk-python — paket berbasis pyproject']
			],
			guarTitle: 'Jaminan dan batas',
			guardBullets: [
				'Pengiriman at-least-once: exponential backoff dengan jitter, max attempts dan max duration bisa diatur; retry habis masuk dead-letter queue.',
				'Replay: satu delivery, batch, rentang waktu, atau filter — selama retensi mengizinkan. Payload kedaluwarsa tidak bisa di-replay, dan dashboard mengatakannya.',
				'Urutan: fan-out route berjalan paralel atau berurutan (execution_order); kegagalan permanen pada route berurutan membatalkan sisanya.',
				'Retensi per tabel dan mengikuti paket di layanan managed; delivery aktif dan baris outbox belum terbit tidak pernah dihapus.',
				'Rahasia saat istirahat: kredensial destination, secret source, dan password SMTP dienkripsi AES-256-GCM; sesi dan API key hanya disimpan sebagai hash SHA-256.',
				'Isolasi: setiap query dan job dibatasi organization → project → environment. Tanpa telemetri — instance hanya bicara ke yang Anda konfigurasi.'
			],
			backTop: 'Kembali ke atas',
			ctaTitle: 'Siap mengirim event pertama?',
			ctaButton: 'Buat board →',
			ctaLink: 'Baca sumbernya di GitHub ↗'
		}
	};

	const lang = $derived(copy[data.locale] ?? copy.en);
</script>

<svelte:head>
	<title>{lang.title}</title>
	<meta name="description" content={lang.description} />
	<meta property="og:title" content={lang.title} />
	<meta property="og:description" content={lang.description} />
	<meta property="og:type" content="website" />
	<meta property="og:url" content="https://payloadfox.com/docs" />
	<link rel="canonical" href="https://payloadfox.com/docs" />
</svelte:head>

<section class="head">
	<span class="type kicker">● {lang.kicker}</span>
	<h1 class="display">{lang.heading}</h1>
	<p class="lead">{lang.lead}</p>
</section>

<div class="docs">
	<nav class="toc" aria-label="On this page">
		<span class="type toc-title">ON THIS PAGE</span>
		{#each lang.toc as item}
			<a href={`#${item.id}`}>{item.label}</a>
		{/each}
		<a class="ext" href="https://github.com/stacklab-cs/payloadfox" rel="noopener">GitHub ↗</a>
	</nav>

	<article class="content">
		<section id="quickstart">
			<h2 class="display">{lang.quickTitle}</h2>
			<p>{lang.quickBody}</p>
			<pre class="code type"><code>{lang.quickCode}</code></pre>
			<p class="callout">{lang.quickCallout}</p>
			<p class="muted">{lang.quickNote}</p>
		</section>

		<section id="send">
			<h2 class="display">{lang.sendTitle}</h2>
			<p>{lang.sendBody}</p>
			<pre class="code type"><code>{lang.sendCode}</code></pre>
			<ul>
				{#each lang.sendBullets as b}<li>{b}</li>{/each}
			</ul>
		</section>

		<section id="connectors">
			<h2 class="display">{lang.connTitle}</h2>
			<p>{lang.connBody}</p>
			<div class="plate conn-plate">
				<dl class="conn-list">
					{#each lang.connectors as [name, desc]}
						<div class="conn-row">
							<dt class="type">{name}</dt>
							<dd>{desc}</dd>
						</div>
					{/each}
				</dl>
			</div>
			<p class="muted">{lang.connNote}</p>
		</section>

		<section id="tunnel">
			<h2 class="display">{lang.tunnelTitle}</h2>
			<p>{lang.tunnelBody}</p>
			<ol class="steps">
				<li>{lang.tunnelSteps[0]}</li>
				<li>
					{lang.tunnelSteps[1]}
					<pre class="code type"><code>{lang.tunnelCode}</code></pre>
				</li>
				<li>{lang.tunnelSteps[2]}</li>
				<li>{lang.tunnelSteps[3]}</li>
			</ol>
		</section>

		<section id="sdks">
			<h2 class="display">{lang.sdkTitle}</h2>
			<p>{lang.sdkBody}</p>
			<ul>
				{#each lang.sdks as [name, desc]}
					<li><strong>{name}</strong> — <span class="type">{desc}</span></li>
				{/each}
			</ul>
		</section>

		<section id="guarantees">
			<h2 class="display">{lang.guarTitle}</h2>
			<ul>
				{#each lang.guardBullets as b}<li>{b}</li>{/each}
			</ul>
		</section>

		<div class="cta-final plate">
			<h2 class="display">{lang.ctaTitle}</h2>
			<div class="cta-row">
				<a class="btn primary" href="/signup">{lang.ctaButton}</a>
				<a class="btn" href="https://github.com/stacklab-cs/payloadfox" rel="noopener">{lang.ctaLink}</a>
			</div>
		</div>
	</article>
</div>

<style>
	.type {
		font-family: var(--font-type);
		font-size: 11.5px;
		font-weight: 700;
		letter-spacing: 0.1em;
		text-transform: uppercase;
		color: var(--muted);
	}
	.head {
		padding: 56px clamp(20px, 6vw, 80px) 44px;
		max-width: 900px;
	}
	.kicker {
		color: var(--red);
		display: inline-block;
		margin-bottom: 14px;
	}
	.display {
		font-family: var(--font-display);
		text-transform: uppercase;
		line-height: 1.04;
		letter-spacing: 0.005em;
		margin: 0;
	}
	h1 {
		font-size: clamp(34px, 5.2vw, 58px);
		max-width: 18ch;
	}
	.lead {
		margin: 18px 0 0;
		font-size: clamp(16px, 1.6vw, 19px);
		line-height: 1.55;
		color: var(--ink-dim);
		max-width: 64ch;
	}
	.docs {
		display: grid;
		grid-template-columns: 220px minmax(0, 1fr);
		gap: clamp(24px, 5vw, 64px);
		padding: 8px clamp(20px, 6vw, 80px) 64px;
		align-items: start;
	}
	.head + .docs {
		border-top: 2px solid var(--ink);
		padding-top: 40px;
	}
	.toc {
		position: sticky;
		top: 20px;
		display: flex;
		flex-direction: column;
		gap: 9px;
	}
	.toc-title {
		margin-bottom: 4px;
	}
	.toc a {
		color: var(--ink-dim);
		font-size: 14px;
		text-decoration: none;
		border-left: 2px solid transparent;
		padding-left: 10px;
	}
	.toc a:hover {
		color: var(--red);
		border-left-color: var(--red);
	}
	.toc .ext {
		margin-top: 8px;
		color: var(--muted);
		font-family: var(--font-type);
		font-size: 11px;
		letter-spacing: 0.08em;
		text-transform: uppercase;
	}
	.content {
		min-width: 0;
		max-width: 760px;
	}
	.content section {
		padding: 0 0 40px;
		margin-bottom: 40px;
		border-bottom: 1px solid var(--line);
		scroll-margin-top: 16px;
	}
	.content h2 {
		font-size: clamp(24px, 3vw, 34px);
		margin-bottom: 14px;
	}
	.content p {
		color: var(--ink-dim);
		line-height: 1.6;
		margin: 0 0 14px;
	}
	.content p.muted {
		color: var(--muted);
		font-size: 14px;
	}
	.content ul,
	.content ol {
		margin: 0 0 14px;
		padding-left: 20px;
		color: var(--ink-dim);
		display: grid;
		gap: 8px;
		line-height: 1.55;
		font-size: 14.5px;
	}
	.content ul li::marker {
		color: var(--red);
	}
	.code {
		margin: 0 0 16px;
		padding: 16px 18px;
		background: var(--paper-3);
		border: 1px solid var(--line-strong);
		border-radius: var(--radius-lg);
		overflow-x: auto;
		font-family: var(--font-mono);
		font-size: 12.5px;
		font-weight: 400;
		line-height: 1.6;
		letter-spacing: 0;
		text-transform: none;
		color: var(--ink);
		white-space: pre;
	}
	.code code {
		font-family: inherit;
	}
	.callout {
		border-left: 3px solid var(--red-bright);
		background: var(--paper-1);
		padding: 12px 16px;
		border-radius: 0 var(--radius) var(--radius) 0;
		color: var(--ink) !important;
		font-size: 14px;
	}
	.plate {
		background: var(--paper-1);
		border: 1px solid var(--line-strong);
		border-radius: var(--radius-lg);
		box-shadow: var(--shadow-plate);
	}
	.conn-plate {
		padding: 8px 18px;
		margin-bottom: 14px;
	}
	.conn-list {
		margin: 0;
	}
	.conn-row {
		display: grid;
		grid-template-columns: 150px minmax(0, 1fr);
		gap: 14px;
		padding: 10px 0;
		border-bottom: 1px solid var(--line);
		align-items: baseline;
	}
	.conn-row:last-child {
		border-bottom: none;
	}
	.conn-row dt {
		color: var(--ink);
		letter-spacing: 0.06em;
	}
	.conn-row dd {
		margin: 0;
		color: var(--ink-dim);
		font-size: 14px;
	}
	.steps li {
		padding-left: 4px;
	}
	.steps li .code {
		margin-top: 10px;
	}
	.cta-final {
		padding: 24px;
		background: var(--paper-2);
	}
	.cta-final h2 {
		font-size: clamp(22px, 2.6vw, 30px);
		margin-bottom: 16px;
	}
	.cta-row {
		display: flex;
		gap: 10px;
		flex-wrap: wrap;
	}
	@media (max-width: 820px) {
		.docs {
			grid-template-columns: 1fr;
		}
		.toc {
			position: static;
			flex-direction: row;
			flex-wrap: wrap;
			gap: 8px 14px;
			padding-bottom: 18px;
			border-bottom: 1px solid var(--line);
		}
		.toc-title {
			width: 100%;
			margin: 0;
		}
		.toc a {
			border-left: none;
			padding: 0;
		}
		.toc .ext {
			margin: 0;
		}
		.conn-row {
			grid-template-columns: 1fr;
			gap: 2px;
		}
	}
</style>
