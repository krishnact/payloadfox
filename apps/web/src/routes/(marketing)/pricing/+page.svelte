<script>
	let { data } = $props();

	// IDs are used only for card labels; prices mirror the plans seeded in
	// migrations/000006_plans.up.sql + 000010_billing_providers.up.sql.
	const copy = {
		en: {
			title: 'Pricing — PayloadFox',
			description:
				'PayloadFox pricing: self-host for free with no event quota, or run on managed payloadfox.com with monthly plans billed in IDR via Doku.',
			kicker: 'PRICING · SHEET 11',
			heading: 'Free on your own iron. Fair when we run it.',
			lead: 'Self-host PayloadFox with no event quota and no telemetry — or let us run it for you at payloadfox.com. Managed plans are billed monthly in Indonesian Rupiah through Doku; export your data and leave any time.',
			perMonth: '/ month',
			usdRef: 'USD list price shown for reference; billing is in IDR via Doku.',
			popular: 'POPULAR',
			unlimited: 'Unlimited',
			events: 'events / month',
			destinations: 'destinations',
			retention: 'day retention',
			ctaFree: 'Start free',
			ctaPaid: 'Start with {name}',
			plans: [
				{
					code: 'free',
					name: 'Free',
					idr: 'Rp 0',
					usd: '$0',
					events: '1,000',
					dest: '3',
					retention: '7',
					note: 'For evaluation and side projects.'
				},
				{
					code: 'starter',
					name: 'Starter',
					idr: 'Rp 315.000',
					usd: '$19',
					events: '100,000',
					dest: '10',
					retention: '30',
					note: 'For production webhooks at small scale.'
				},
				{
					code: 'growth',
					name: 'Growth',
					idr: 'Rp 1.635.000',
					usd: '$99',
					events: '1,000,000',
					dest: '50',
					retention: '90',
					note: 'For teams routing several integrations.',
					popular: true
				},
				{
					code: 'business',
					name: 'Business',
					idr: 'Rp 8.235.000',
					usd: '$499',
					events: null,
					dest: null,
					retention: '365',
					note: 'For high-volume, long-retention workloads.'
				}
			],
			compareTitle: 'Self-hosted vs managed',
			compareHead: ['', 'Self-hosted (OSS)', 'Managed payloadfox.com'],
			compare: [
				['Gateway, 16 connectors, tunnel, workflows, dashboard', 'Everything', 'Everything'],
				['Event quota / plan enforcement', 'None — unlimited', 'Plan-based'],
				['Billing', '—', 'Doku (IDR, hosted checkout)'],
				['Telemetry', 'None', 'None'],
				['Scaling, backups, upgrades', 'You', 'Us'],
				['Data location', 'Your servers', 'Managed cloud — export any time'],
				['License', 'Apache-2.0', 'Same open-source core']
			],
			faqTitle: 'Questions',
			faq: [
				{
					q: 'Is the open-source edition really unlimited?',
					a: 'Yes. EDITION=oss is the default build: no code-level caps, no expiry timers, no phone-home. Run it on your own Docker host or Swarm cluster for as long as you like.'
				},
				{
					q: 'How does billing work on payloadfox.com?',
					a: 'Pick a plan in the dashboard under Billing & usage. Checkout is hosted by Doku in Indonesian Rupiah (cards, virtual accounts, e-wallets); your plan activates as soon as the signed payment notification arrives.'
				},
				{
					q: 'What happens when I hit my monthly event quota?',
					a: 'Ingestion answers 429 until the quota resets or you move up a plan — nothing is silently dropped. Usage is metered per calendar month and visible in the dashboard.'
				},
				{
					q: 'Can I move between managed and self-hosted?',
					a: 'Yes. Managed cloud runs the same open-source core. Export your data and point the same containers at your own Postgres, Redis and tunnel edge.'
				}
			],
			ctaTitle: 'Start on the free plan.',
			ctaLead: 'No credit card. A production environment is ready the moment you sign up — upgrade from the dashboard when you need more.',
			ctaButton: 'Start a board →'
		},
		id: {
			title: 'Harga — PayloadFox',
			description:
				'Harga PayloadFox: self-host gratis tanpa kuota event, atau pakai payloadfox.com dengan paket bulanan dibayar dalam Rupiah lewat Doku.',
			kicker: 'HARGA · LEMBAR 11',
			heading: 'Gratis di server sendiri. Wajar saat kami yang jalankan.',
			lead: 'Self-host PayloadFox tanpa kuota event dan tanpa telemetri — atau biarkan kami yang menjalankannya di payloadfox.com. Paket managed ditagih bulanan dalam Rupiah melalui Doku; ekspor data dan berhenti kapan saja.',
			perMonth: '/ bulan',
			usdRef: 'Harga USD hanya sebagai referensi; penagihan dalam IDR via Doku.',
			popular: 'POPULER',
			unlimited: 'Tanpa batas',
			events: 'event / bulan',
			destinations: 'destination',
			retention: 'hari retensi',
			ctaFree: 'Mulai gratis',
			ctaPaid: 'Mulai dengan {name}',
			plans: [
				{
					code: 'free',
					name: 'Free',
					idr: 'Rp 0',
					usd: '$0',
					events: '1.000',
					dest: '3',
					retention: '7',
					note: 'Untuk evaluasi dan proyek sampingan.'
				},
				{
					code: 'starter',
					name: 'Starter',
					idr: 'Rp 315.000',
					usd: '$19',
					events: '100.000',
					dest: '10',
					retention: '30',
					note: 'Untuk webhook produksi skala kecil.'
				},
				{
					code: 'growth',
					name: 'Growth',
					idr: 'Rp 1.635.000',
					usd: '$99',
					events: '1.000.000',
					dest: '50',
					retention: '90',
					note: 'Untuk tim dengan beberapa integrasi.',
					popular: true
				},
				{
					code: 'business',
					name: 'Business',
					idr: 'Rp 8.235.000',
					usd: '$499',
					events: null,
					dest: null,
					retention: '365',
					note: 'Untuk trafik besar dan retensi panjang.'
				}
			],
			compareTitle: 'Self-hosted vs managed',
			compareHead: ['', 'Self-hosted (OSS)', 'Managed payloadfox.com'],
			compare: [
				['Gateway, 16 konektor, tunnel, workflow, dashboard', 'Semua', 'Semua'],
				['Kuota event / penegakan paket', 'Tidak ada — tanpa batas', 'Berdasarkan paket'],
				['Penagihan', '—', 'Doku (IDR, hosted checkout)'],
				['Telemetri', 'Tidak ada', 'Tidak ada'],
				['Scaling, backup, upgrade', 'Anda', 'Kami'],
				['Lokasi data', 'Server Anda', 'Managed cloud — ekspor kapan saja'],
				['Lisensi', 'Apache-2.0', 'Inti open-source yang sama']
			],
			faqTitle: 'Pertanyaan',
			faq: [
				{
					q: 'Apakah edisi open-source benar-benar tanpa batas?',
					a: 'Ya. EDITION=oss adalah build default: tanpa batas di kode, tanpa kedaluwarsa, tanpa phone-home. Jalankan di Docker host atau klaster Swarm Anda selama yang Anda mau.'
				},
				{
					q: 'Bagaimana cara bayar di payloadfox.com?',
					a: 'Pilih paket di dashboard pada menu Billing & usage. Checkout di-host oleh Doku dalam Rupiah (kartu, virtual account, e-wallet); paket aktif begitu notifikasi pembayaran bertanda tangan masuk.'
				},
				{
					q: 'Apa yang terjadi jika kuota event bulanan habis?',
					a: 'Ingestion membalas 429 sampai kuota reset atau Anda naik paket — tidak ada event yang dibuang diam-diam. Pemakaian dicatat per bulan kalender dan terlihat di dashboard.'
				},
				{
					q: 'Bisakah pindah antara managed dan self-hosted?',
					a: 'Bisa. Managed cloud menjalankan inti open-source yang sama. Ekspor data Anda dan arahkan container yang sama ke Postgres, Redis, dan edge tunnel Anda sendiri.'
				}
			],
			ctaTitle: 'Mulai dari paket gratis.',
			ctaLead: 'Tanpa kartu kredit. Environment produksi langsung siap begitu Anda daftar — upgrade dari dashboard saat butuh lebih.',
			ctaButton: 'Buat board →'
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
	<meta property="og:url" content="https://payloadfox.com/pricing" />
	<link rel="canonical" href="https://payloadfox.com/pricing" />
</svelte:head>

<section class="head">
	<span class="type kicker">● {lang.kicker}</span>
	<h1 class="display">{lang.heading}</h1>
	<p class="lead">{lang.lead}</p>
</section>

<section class="plans" aria-label={lang.compareTitle}>
	{#each lang.plans as plan (plan.code)}
		<article class="plate plan" class:featured={plan.popular}>
			<div class="plan-top">
				<span class="type plan-code">{plan.code.toUpperCase()}</span>
				{#if plan.popular}<span class="badge popular">{lang.popular}</span>{/if}
			</div>
			<h2 class="display plan-name">{plan.name}</h2>
			<div class="price">
				<span class="amount display">{plan.idr}</span>
				<span class="per type">{lang.perMonth}</span>
			</div>
			<div class="usd type">{plan.usd} {lang.perMonth}</div>
			<ul class="specs">
				<li>
					<span>{plan.events ?? lang.unlimited}</span>
					<span class="dots" aria-hidden="true"></span>
					<span class="label type">{lang.events}</span>
				</li>
				<li>
					<span>{plan.dest ?? lang.unlimited}</span>
					<span class="dots" aria-hidden="true"></span>
					<span class="label type">{lang.destinations}</span>
				</li>
				<li>
					<span>{plan.retention}</span>
					<span class="dots" aria-hidden="true"></span>
					<span class="label type">{lang.retention}</span>
				</li>
			</ul>
			<p class="note">{plan.note}</p>
			<a class="btn primary" href="/signup">
				{plan.code === 'free' ? lang.ctaFree : lang.ctaPaid.replace('{name}', plan.name)}
			</a>
		</article>
	{/each}
	<p class="fine type">* {lang.usdRef}</p>
</section>

<section class="compare">
	<div class="head-row">
		<h2 class="display">{lang.compareTitle}</h2>
		<span class="head-note type">LEDGER</span>
	</div>
	<div class="plate table-plate">
		<table>
			<thead>
				<tr>
					{#each lang.compareHead as h, i}
						<th class:num={i > 0}>{h}</th>
					{/each}
				</tr>
			</thead>
			<tbody>
				{#each lang.compare as row}
					<tr>
						<td>{row[0]}</td>
						<td class="num">{row[1]}</td>
						<td class="num strong">{row[2]}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
</section>

<section class="faq">
	<div class="head-row">
		<h2 class="display">{lang.faqTitle}</h2>
		<span class="head-note type">F.A.Q.</span>
	</div>
	<div class="faq-grid">
		{#each lang.faq as item}
			<details class="plate faq-item">
				<summary>{item.q}<span class="plus" aria-hidden="true">+</span></summary>
				<p>{item.a}</p>
			</details>
		{/each}
	</div>
</section>

<section class="cta-final plate">
	<h2 class="display">{lang.ctaTitle}</h2>
	<p class="lead">{lang.ctaLead}</p>
	<a class="btn primary" href="/signup">{lang.ctaButton}</a>
</section>

<style>
	section {
		padding: 56px clamp(20px, 6vw, 80px);
		border-top: 2px solid var(--ink);
	}
	section:first-of-type {
		border-top: none;
		padding-top: 56px;
	}
	.head {
		max-width: 880px;
	}
	.type {
		font-family: var(--font-type);
		font-size: 11.5px;
		font-weight: 700;
		letter-spacing: 0.1em;
		text-transform: uppercase;
		color: var(--muted);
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
		max-width: 16ch;
	}
	.lead {
		margin: 18px 0 0;
		font-size: clamp(16px, 1.6vw, 19px);
		line-height: 1.55;
		color: var(--ink-dim);
		max-width: 62ch;
	}
	.plans {
		display: grid;
		grid-template-columns: repeat(4, minmax(0, 1fr));
		gap: 18px;
		align-items: stretch;
	}
	.plate {
		background: var(--paper-1);
		border: 1px solid var(--line-strong);
		border-radius: var(--radius-lg);
		box-shadow: var(--shadow-plate);
		padding: 20px;
		position: relative;
	}
	.plan {
		display: flex;
		flex-direction: column;
		gap: 10px;
	}
	.plan.featured {
		border-color: var(--red-bright);
		box-shadow: var(--shadow-plate), inset 0 0 0 1px var(--red-bright);
	}
	.plan-top {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
	}
	.plan-code {
		color: var(--muted);
	}
	.badge {
		font-family: var(--font-type);
		font-size: 10px;
		font-weight: 700;
		letter-spacing: 0.1em;
		padding: 3px 7px;
		border: 1px solid var(--ink);
		border-radius: var(--radius);
		background: var(--paper-2);
		color: var(--ink);
	}
	.badge.popular {
		background: var(--red-bright);
		border-color: var(--red-bright);
		color: var(--paper-1);
	}
	.plan-name {
		font-size: 24px;
	}
	.price {
		display: flex;
		align-items: baseline;
		gap: 6px;
		flex-wrap: wrap;
	}
	.amount {
		font-size: 26px;
		font-weight: 600;
		letter-spacing: 0.01em;
	}
	.per {
		letter-spacing: 0.04em;
	}
	.usd {
		margin-top: -6px;
		letter-spacing: 0.04em;
		text-transform: none;
	}
	.specs {
		list-style: none;
		margin: 10px 0 4px;
		padding: 0;
		display: grid;
		gap: 7px;
		font-size: 14px;
	}
	.specs li {
		display: flex;
		align-items: baseline;
		gap: 6px;
	}
	.specs .label {
		color: var(--muted);
		letter-spacing: 0.05em;
		white-space: nowrap;
	}
	.dots {
		flex: 1;
		border-bottom: 1px dotted var(--line-strong);
		min-width: 10px;
	}
	.note {
		color: var(--muted);
		font-size: 13px;
		margin: 0 0 6px;
		flex: 1;
	}
	.fine {
		grid-column: 1 / -1;
		margin: 4px 0 0;
		letter-spacing: 0.04em;
		text-transform: none;
		font-weight: 400;
	}
	.head-row {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
		gap: 16px;
		margin-bottom: 20px;
	}
	h2 {
		font-size: clamp(22px, 2.6vw, 30px);
	}
	.head-note {
		white-space: nowrap;
	}
	.table-plate {
		padding: 6px 20px;
		overflow-x: auto;
	}
	table {
		width: 100%;
		border-collapse: collapse;
		font-size: 14.5px;
	}
	th,
	td {
		padding: 12px 10px;
		text-align: left;
		border-bottom: 1px solid var(--line);
	}
	tr:last-child td {
		border-bottom: none;
	}
	th {
		font-family: var(--font-type);
		font-size: 11px;
		letter-spacing: 0.1em;
		text-transform: uppercase;
		color: var(--muted);
		font-weight: 700;
	}
	.num {
		width: 24%;
	}
	.strong {
		font-weight: 600;
	}
	.faq-grid {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 14px;
	}
	.faq-item {
		padding: 0;
	}
	summary {
		list-style: none;
		cursor: pointer;
		padding: 16px 20px;
		font-family: var(--font-display);
		font-weight: 600;
		font-size: 17px;
		text-transform: uppercase;
		letter-spacing: 0.02em;
		display: flex;
		justify-content: space-between;
		gap: 16px;
		align-items: center;
	}
	summary::-webkit-details-marker {
		display: none;
	}
	.plus {
		color: var(--red);
		font-size: 20px;
		line-height: 1;
	}
	details[open] .plus {
		transform: rotate(45deg);
	}
	.faq-item p {
		margin: 0;
		padding: 0 20px 18px;
		color: var(--ink-dim);
		font-size: 14.5px;
		line-height: 1.55;
	}
	.cta-final {
		text-align: left;
		background: var(--paper-2);
		border-top: 2px solid var(--ink);
	}
	.cta-final h2 {
		font-size: clamp(26px, 3.4vw, 40px);
		margin-bottom: 12px;
	}
	.cta-final .lead {
		margin-top: 0;
	}
	.cta-final .btn {
		display: inline-flex;
		margin-top: 18px;
	}
	@media (max-width: 1020px) {
		.plans {
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}
	}
	@media (max-width: 640px) {
		section {
			padding: 40px 18px;
		}
		.plans {
			grid-template-columns: 1fr;
		}
		.faq-grid {
			grid-template-columns: 1fr;
		}
		.num {
			width: auto;
		}
		.table-plate {
			padding: 4px 12px;
		}
	}
</style>
