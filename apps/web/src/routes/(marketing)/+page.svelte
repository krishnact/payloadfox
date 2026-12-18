<script>
	import { makeT } from '$lib/i18n/index.js';

	let { data } = $props();
	let t = $derived(makeT(data.locale));

	const connectors = [
		'HTTP',
		'Tunnel',
		'Slack',
		'Kafka',
		'Redis Streams',
		'NATS',
		'RabbitMQ',
		'Postgres',
		'MySQL',
		'MongoDB',
		'MQTT',
		'Discord',
		'Email',
		'S3 / MinIO',
		'Amazon SQS',
		'Google Pub/Sub'
	];

	const lanes = [
		{ dest: 'payments-api', state: 'green', delay: '0s' },
		{ dest: 'warehouse-sync', state: 'amber', delay: '0.6s' },
		{ dest: 'on-call-slack', state: 'green', delay: '1.1s' },
		{ dest: 'internal-billing (tunnel)', state: 'red', delay: '1.6s' }
	];
</script>

<svelte:head>
	<title>{t('meta.title')}</title>
</svelte:head>

<section class="hero">
	<div class="hero-copy">
		<div class="kicker">{t('hero.kicker')}</div>
		<h1>{t('hero.title')}</h1>
		<p class="lead hero-lead">
			{t('hero.lead')}
		</p>
		<div class="hero-ctas">
			<a class="btn" href="/signup">{t('hero.cta_primary')}</a>
			<a class="btn ghost" href="#how">{t('hero.cta_secondary')}</a>
		</div>
		<p class="hero-fine mono">curl -X POST .../v1/sources/&lt;key&gt;/events → 202 accepted</p>
	</div>

	<div class="board panel" aria-label={t('hero.board_label')}>
		<div class="board-head">
			<span class="kicker">{t('hero.board_kicker')}</span>
			<span class="badge">{t('hero.board_badge')}</span>
		</div>
		<div class="board-source">
			<span class="mono">src_payments</span>
			<span class="lamp green">{t('hero.event_received')}</span>
		</div>
		<div class="board-lanes">
			{#each lanes as lane}
				<div class="lane" style={`--d:${lane.delay}`}>
					<span class="lane-dest mono">{lane.dest}</span>
					<span class="wire" />
					<span class="lamp {lane.state}">
						{lane.state === 'green' ? t('hero.delivered') : lane.state === 'amber' ? t('hero.retrying') : t('hero.dead_letter')}
					</span>
				</div>
			{/each}
		</div>
	</div>
</section>

<section class="how" id="how">
	<div class="kicker">{t('how.kicker')}</div>
	<h2>{t('how.title')}</h2>
	<div class="steps">
		<div class="panel step">
			<span class="step-n">01</span>
			<h3>{t('how.step1_title')}</h3>
			<p>
				{t('how.step1_body')}
			</p>
		</div>
		<div class="panel step">
			<span class="step-n">02</span>
			<h3>{t('how.step2_title')}</h3>
			<p>
				{t('how.step2_body')}
			</p>
		</div>
		<div class="panel step">
			<span class="step-n">03</span>
			<h3>{t('how.step3_title')}</h3>
			<p>
				{t('how.step3_body')}
			</p>
		</div>
	</div>
</section>

<section class="tunnel">
	<div class="tunnel-copy">
		<div class="kicker">{t('tunnel.kicker')}</div>
		<h2>{t('tunnel.title')}</h2>
		<p class="lead">
			{t('tunnel.lead')}
		</p>
		<ul class="tunnel-facts">
			<li>{t('tunnel.fact1')}</li>
			<li>{t('tunnel.fact2')}</li>
			<li>{t('tunnel.fact3')}</li>
		</ul>
	</div>
	<div class="panel tunnel-diagram" aria-hidden="true">
		<div class="td-row"><span class="badge">{t('tunnel.cloud_router')}</span><span class="wire wire-in" /></div>
		<div class="td-tunnel">
			<span class="mono">{t('tunnel.stream_label')}</span>
		</div>
		<div class="td-row"><span class="wire wire-out" /><span class="badge">{t('tunnel.your_network')}</span></div>
		<div class="td-services">
			<span class="lamp green">billing-internal</span>
			<span class="lamp green">db-primary</span>
			<span class="lamp grey">{t('tunnel.refused')}</span>
		</div>
	</div>
</section>

<section class="connectors">
	<div class="kicker">{t('connectors.kicker')}</div>
	<h2>{t('connectors.title')}</h2>
	<div class="chip-grid">
		{#each connectors as c}
			<span class="chip mono">{c}</span>
		{/each}
	</div>
</section>

<section class="cta-final panel">
	<h2>{t('final_cta.title')}</h2>
	<p class="lead">{t('final_cta.lead')}</p>
	<a class="btn" href="/signup">{t('final_cta.button')}</a>
</section>

<style>
	section {
		padding: 72px clamp(20px, 6vw, 80px);
	}
	.hero {
		display: grid;
		grid-template-columns: 1.1fr 1fr;
		gap: 48px;
		align-items: center;
		padding-top: 56px;
	}
	.hero h1 {
		font-size: clamp(34px, 4.4vw, 54px);
		line-height: 1.05;
		margin-bottom: 18px;
	}
	.hero-lead {
		font-size: 17px;
		max-width: 46ch;
	}
	.hero-ctas {
		display: flex;
		gap: 12px;
		margin: 24px 0 16px;
	}
	.hero-fine {
		color: var(--muted);
		font-size: 12px;
	}

	.board {
		margin: 0;
	}
	.board-head {
		display: flex;
		justify-content: space-between;
		align-items: center;
		margin-bottom: 16px;
	}
	.board-source {
		display: flex;
		justify-content: space-between;
		align-items: center;
		padding: 10px 12px;
		background: var(--iron-0);
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		margin-bottom: 14px;
	}
	.board-lanes {
		display: flex;
		flex-direction: column;
		gap: 10px;
	}
	.lane {
		display: grid;
		grid-template-columns: 1fr 40px auto;
		align-items: center;
		gap: 8px;
	}
	.lane-dest {
		font-size: 12px;
		color: var(--ivory-dim);
	}
	.wire {
		height: 2px;
		background: linear-gradient(90deg, var(--brass-dim), var(--brass));
		position: relative;
		animation: pulse 2.4s ease-in-out infinite;
		animation-delay: var(--d);
	}
	@keyframes pulse {
		0%,
		100% {
			opacity: 0.35;
		}
		50% {
			opacity: 1;
		}
	}

	.how {
		border-top: 1px solid var(--line);
	}
	.steps {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 18px;
		margin-top: 24px;
	}
	.step {
		margin: 0;
	}
	.step-n {
		font-family: var(--font-display);
		font-size: 13px;
		color: var(--brass);
		font-weight: 700;
	}
	.step h3 {
		margin: 8px 0 8px;
	}
	.step p {
		color: var(--ivory-dim);
		font-size: 14px;
		margin: 0;
	}

	.tunnel {
		border-top: 1px solid var(--line);
		display: grid;
		grid-template-columns: 1.1fr 1fr;
		gap: 48px;
		align-items: center;
	}
	.tunnel-facts {
		list-style: none;
		padding: 0;
		margin: 18px 0 0;
		display: flex;
		flex-direction: column;
		gap: 10px;
	}
	.tunnel-facts li {
		padding-left: 18px;
		position: relative;
		color: var(--ivory-dim);
		font-size: 14px;
	}
	.tunnel-facts li::before {
		content: '';
		position: absolute;
		left: 0;
		top: 7px;
		width: 7px;
		height: 7px;
		border-radius: 50%;
		background: var(--signal-green);
		box-shadow: 0 0 6px var(--signal-green);
	}
	.tunnel-diagram {
		margin: 0;
	}
	.td-row {
		display: flex;
		align-items: center;
		gap: 10px;
	}
	.wire-in,
	.wire-out {
		flex: 1;
		height: 2px;
		background: var(--line-strong);
	}
	.td-tunnel {
		text-align: center;
		margin: 14px 0;
		padding: 10px;
		border: 1px dashed var(--brass-dim);
		border-radius: var(--radius);
		color: var(--brass-bright);
		font-size: 11px;
	}
	.td-services {
		margin-top: 16px;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}

	.connectors {
		border-top: 1px solid var(--line);
	}
	.chip-grid {
		display: flex;
		flex-wrap: wrap;
		gap: 10px;
		margin-top: 20px;
	}
	.chip {
		padding: 8px 14px;
		border: 1px solid var(--line-strong);
		border-radius: 999px;
		font-size: 12.5px;
		color: var(--ivory-dim);
		background: var(--iron-2);
	}

	.cta-final {
		text-align: center;
		margin: 0 clamp(20px, 6vw, 80px) 80px;
		padding: 56px 20px;
	}
	.cta-final .lead {
		margin: 0 auto 20px;
	}

	@media (max-width: 860px) {
		.hero,
		.tunnel {
			grid-template-columns: 1fr;
		}
		.steps {
			grid-template-columns: 1fr;
		}
	}
</style>
