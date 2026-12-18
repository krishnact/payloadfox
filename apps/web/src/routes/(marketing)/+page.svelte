<script>
	import { makeT } from '$lib/i18n/index.js';

	let { data } = $props();
	let t = $derived(makeT(data.locale));

	// The exchange directory: real PayloadFox connector types, real
	// synthetic event data (labeled as such on the plate).
	const lanes = [
		{ dest: 'payments-api', line: 'HTTP', state: 'green', delay: '0s' },
		{ dest: 'warehouse-sync', line: 'KAFKA', state: 'amber', delay: '0.5s' },
		{ dest: 'on-call-slack', line: 'SLACK', state: 'green', delay: '1s' },
		{ dest: 'internal-billing', line: 'TUNNEL', state: 'red', delay: '1.5s' }
	];

	const stages = ['INBOUND', 'SELECTED PATH', 'RING'];

	const directory = [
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
</script>

<svelte:head>
	<title>{t('meta.title')}</title>
	<meta
		name="description"
		content="PayloadFox takes one webhook in and routes it to every destination that should see it — HTTP, Slack, Kafka, your database, or a service behind no public port at all. Durable, retried, and replayable."
	/>
	<meta property="og:title" content={t('meta.title')} />
	<meta
		property="og:description"
		content="Durable, idempotent event ingestion with fan-out to 16 destination types — including private networks, via the outbound-only tunnel agent."
	/>
	<meta property="og:type" content="website" />
	<meta property="og:url" content="https://payloadfox.com/" />
	<link rel="canonical" href="https://payloadfox.com/" />
</svelte:head>

<section class="hero">
	<div class="title-block">
		<h1 class="display">{t('hero.title')}</h1>
		<p class="lead">
			{t('hero.lead')}
		</p>
		<div class="hero-ctas">
			<a class="btn primary" href="/signup">{t('hero.cta_primary')}</a>
			<a class="btn" href="#how">{t('hero.cta_secondary')}</a>
		</div>
		<p class="hero-fine type">curl -X POST .../v1/sources/&lt;key&gt;/events → 202 accepted</p>
	</div>

	<div class="plate ladder-plate" aria-label={t('hero.board_label')}>
		<div class="plate-head">
			<span class="type">{t('hero.board_kicker')}</span>
			<span class="badge">{t('hero.board_badge')}</span>
		</div>
		<div class="ladder">
			<div class="rules" aria-hidden="true">
				<span></span><span></span><span></span><span></span>
			</div>
			<div class="stage-row" aria-hidden="true">
				<span class="stage s1 type">{stages[0]}</span>
				<span class="stage s2 type">{stages[1]}</span>
				<span class="stage s3 type">{stages[2]}</span>
			</div>
			{#each lanes as lane, i}
				<div class="lane" style={`--d:${i * 0.12}s`}>
					<span class="wire w-src"></span>
					<span class="wire"></span>
					<span class="wire"></span>
					<span class="wire {lane.state === 'red' ? 'open' : ''}"></span>
					<span class="node" class:blue={lane.line === 'TUNNEL'}></span>
					<span class="dest type">{lane.dest}<em>{lane.line}</em></span>
					<span class="lamp {lane.state}">
						{lane.state === 'green' ? t('hero.delivered') : lane.state === 'amber' ? t('hero.retrying') : t('hero.dead_letter')}
					</span>
					{#if i === 0}<span class="pulse" aria-hidden="true"></span>{/if}
				</div>
			{/each}
		</div>
		<div class="plate-foot type">
			<span>● {t('hero.event_received')}</span>
			<span class="legend-blue">— {t('tunnel.your_network')}</span>
		</div>
	</div>
</section>

<section class="how" id="how">
	<div class="head-row">
		<h2 class="display">{t('how.title')}</h2>
		<span class="head-note">{t('how.kicker')}</span>
	</div>
	<div class="steps">
		<div class="plate step">
			<span class="step-n">01</span>
			<h3>{t('how.step1_title')}</h3>
			<p>{t('how.step1_body')}</p>
		</div>
		<div class="plate step">
			<span class="step-n">02</span>
			<h3>{t('how.step2_title')}</h3>
			<p>{t('how.step2_body')}</p>
		</div>
		<div class="plate step">
			<span class="step-n">03</span>
			<h3>{t('how.step3_title')}</h3>
			<p>{t('how.step3_body')}</p>
		</div>
	</div>
</section>

<section class="pbx">
	<div class="pbx-copy">
		<div class="head-row">
			<h2 class="display">{t('tunnel.title')}</h2>
			<span class="head-note">{t('tunnel.kicker')}</span>
		</div>
		<p class="lead">
			{t('tunnel.lead')}
		</p>
		<ul class="pbx-facts">
			<li>{t('tunnel.fact1')}</li>
			<li>{t('tunnel.fact2')}</li>
			<li>{t('tunnel.fact3')}</li>
		</ul>
	</div>
	<div class="plate pbx-plate" aria-hidden="true">
		<div class="pbx-row">
			<span class="badge">{t('tunnel.cloud_router')}</span>
			<span class="pbx-wire" />
		</div>
		<div class="pbx-tunnel type">{t('tunnel.stream_label')}</div>
		<div class="pbx-row">
			<span class="pbx-wire" />
			<span class="badge">{t('tunnel.your_network')}</span>
		</div>
		<div class="pbx-extensions">
			<span class="ext"><i></i>billing-internal</span>
			<span class="ext"><i></i>db-primary</span>
			<span class="ext refused"><i></i>{t('tunnel.refused')}</span>
		</div>
	</div>
</section>

<section class="directory">
	<div class="head-row">
		<h2 class="display">{t('connectors.title')}</h2>
		<span class="head-note">{t('connectors.kicker')}</span>
	</div>
	<ol class="dir-grid">
		{#each directory as name, i}
			<li class="dir-entry">
				<span class="dir-n">{String(i + 1).padStart(2, '0')}</span>
				<span class="type">{name}</span>
			</li>
		{/each}
	</ol>
</section>

<section class="cta-final plate">
	<h2 class="display">{t('final_cta.title')}</h2>
	<p class="lead">{t('final_cta.lead')}</p>
	<a class="btn key" href="/signup">{t('final_cta.button')}</a>
</section>

<style>
	/* every section is a region of one drawing sheet */
	section {
		padding: 72px clamp(20px, 6vw, 80px);
		border-top: 2px solid var(--ink);
	}
	.hero {
		display: grid;
		grid-template-columns: 1.05fr 1fr;
		gap: 56px;
		align-items: center;
		padding-top: 64px;
		border-top: none;
	}
	.display {
		font-family: var(--font-display);
		text-transform: uppercase;
		line-height: 1.02;
		letter-spacing: 0.005em;
	}
	.hero h1 {
		font-size: clamp(40px, 4.6vw, 62px);
		margin-bottom: 18px;
	}
	.hero .lead {
		font-size: 16.5px;
		max-width: 46ch;
	}
	.hero-ctas {
		display: flex;
		gap: 12px;
		margin: 26px 0 16px;
	}
	.hero-fine {
		color: var(--muted);
		font-size: 12px;
	}
	.type {
		font-family: var(--font-type);
	}

	/* ---------- the call-progress plate ---------- */
	.plate {
		position: relative;
		background: var(--paper-1);
		border: 1.5px solid var(--ink);
		border-radius: var(--radius-lg);
		box-shadow: var(--shadow-plate);
		padding: 18px 20px;
	}
	.plate::before {
		content: '';
		position: absolute;
		inset: 5px;
		border: 1px dashed var(--line-strong);
		border-radius: 2px;
		pointer-events: none;
	}
	.plate-head {
		display: flex;
		justify-content: space-between;
		align-items: center;
		margin-bottom: 14px;
	}
	.plate-head .type {
		font-size: 12px;
		font-weight: 700;
		letter-spacing: 0.18em;
		text-transform: uppercase;
	}
	.ladder {
		--cols: repeat(4, 1fr) 14px 166px 130px;
		--tail: 310px;
		position: relative;
		padding: 2px 0 8px;
	}
	/* the printed column rules of the number block */
	.rules {
		position: absolute;
		inset: 0;
		display: grid;
		grid-template-columns: var(--cols);
		pointer-events: none;
	}
	.rules span {
		border-left: 1px solid var(--line);
	}
	.rules span:first-child {
		border-left: none;
	}
	.stage-row {
		display: grid;
		grid-template-columns: var(--cols);
		margin-bottom: 6px;
	}
	.stage {
		font-size: 11px;
		font-weight: 700;
		letter-spacing: 0.08em;
		color: var(--muted);
		white-space: nowrap;
	}
	.stage.s1 {
		grid-column: 1 / 5;
	}
	.stage.s2 {
		grid-column: 5 / 7;
		padding-left: 6px;
	}
	.stage.s3 {
		grid-column: 7 / 8;
		padding-left: 8px;
	}
	.lane {
		position: relative;
		display: grid;
		grid-template-columns: var(--cols);
		align-items: center;
		height: 28px;
	}
	.wire {
		height: 2px;
		background: var(--red-bright);
	}
	.wire.w-src {
		background: var(--ink);
	}
	.wire.open {
		background: transparent;
		border-top: 2px dashed var(--line-strong);
		height: 0;
	}
	.node {
		width: 9px;
		height: 9px;
		border-radius: 50%;
		border: 2px solid var(--ink);
		background: var(--red-bright);
		margin-left: -4px;
	}
	.node.blue {
		border-color: var(--blue);
		background: var(--blue);
	}
	.dest {
		font-size: 12.5px;
		font-weight: 700;
		color: var(--ink);
		display: flex;
		gap: 8px;
		align-items: baseline;
		white-space: nowrap;
	}
	.dest em {
		font-style: normal;
		font-size: 10px;
		letter-spacing: 0.12em;
		color: var(--muted);
	}
	.lane .lamp {
		justify-self: start;
		margin-left: 10px;
		white-space: nowrap;
	}
	/* the call itself: one pulse per cycle down the selected trunk */
	.pulse {
		position: absolute;
		left: -42px;
		top: 50%;
		width: 42px;
		height: 2px;
		margin-top: -1px;
		background: linear-gradient(90deg, transparent, var(--red-bright) 82%);
		animation: traverse 4.4s steps(26, end) infinite;
	}
	.pulse::after {
		content: '';
		position: absolute;
		right: -4px;
		top: -3.5px;
		width: 9px;
		height: 9px;
		border-radius: 50%;
		background: var(--red-bright);
		box-shadow: 0 0 0 3px rgba(178, 58, 44, 0.16);
	}
	.lane:first-child .node {
		animation: answer 4.4s steps(1, end) infinite;
	}
	@keyframes traverse {
		0% {
			left: -42px;
			opacity: 0;
		}
		6% {
			opacity: 1;
		}
		44% {
			left: calc(100% - var(--tail) - 42px);
			opacity: 1;
		}
		50%,
		100% {
			left: calc(100% - var(--tail) - 42px);
			opacity: 0;
		}
	}
	@keyframes answer {
		0%,
		43% {
			transform: scale(1);
		}
		46% {
			transform: scale(1.7);
		}
		52%,
		100% {
			transform: scale(1);
		}
	}
	.plate-foot {
		display: flex;
		justify-content: space-between;
		font-size: 11px;
		letter-spacing: 0.1em;
		color: var(--muted);
		padding-top: 8px;
		border-top: 1px solid var(--line);
	}
	.legend-blue {
		color: var(--blue);
	}

	/* ---------- how: call progress ---------- */
	.how .steps {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 18px;
		margin-top: 28px;
	}
	.step {
		margin: 0;
	}
	.step-n {
		font-family: var(--font-display);
		font-size: 15px;
		font-weight: 600;
		color: var(--red);
		letter-spacing: 0.08em;
	}
	.step h3 {
		margin: 10px 0 8px;
	}
	.step p {
		color: var(--ink-dim);
		font-size: 14px;
		margin: 0;
	}

	/* ---------- private exchange ---------- */
	.pbx {
		display: grid;
		grid-template-columns: 1.1fr 1fr;
		gap: 56px;
		align-items: center;
	}
	.pbx h2 {
		font-size: clamp(26px, 3vw, 38px);
	}
	.pbx-facts {
		list-style: none;
		padding: 0;
		margin: 18px 0 0;
		display: flex;
		flex-direction: column;
		gap: 10px;
	}
	.pbx-facts li {
		padding-left: 20px;
		position: relative;
		color: var(--ink-dim);
		font-size: 14px;
	}
	.pbx-facts li::before {
		content: '';
		position: absolute;
		left: 0;
		top: 7px;
		width: 8px;
		height: 8px;
		background: var(--green);
		clip-path: polygon(0 0, 100% 0, 100% 100%);
	}
	.pbx-plate {
		padding: 26px 28px;
	}
	.pbx-row {
		display: flex;
		align-items: center;
		gap: 10px;
	}
	.pbx-wire {
		flex: 1;
		height: 2px;
		background: var(--blue);
	}
	.pbx-tunnel {
		text-align: center;
		margin: 14px 0;
		padding: 10px;
		border: 1.5px dashed var(--blue);
		border-radius: var(--radius);
		color: var(--blue);
		font-size: 11.5px;
		font-weight: 700;
		letter-spacing: 0.12em;
		background: var(--blue-dim);
	}
	.pbx-extensions {
		margin-top: 16px;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.ext {
		display: flex;
		align-items: center;
		gap: 10px;
		font-family: var(--font-mono);
		font-size: 12.5px;
		color: var(--ink-dim);
	}
	.ext i {
		width: 14px;
		height: 2px;
		background: var(--blue);
	}
	.ext.refused {
		color: var(--muted);
	}
	.ext.refused i {
		background: repeating-linear-gradient(45deg, var(--line-strong) 0 3px, transparent 3px 6px);
	}

	/* ---------- line directory ---------- */
	.dir-grid {
		list-style: none;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
		gap: 10px 22px;
		padding: 0;
		margin: 28px 0 0;
	}
	.dir-entry {
		display: flex;
		align-items: baseline;
		gap: 10px;
		padding: 8px 10px;
		border-bottom: 1px solid var(--line);
		font-size: 13.5px;
		color: var(--ink);
		background: var(--paper-1);
		border-radius: var(--radius);
		border: 1px solid var(--line);
	}
	.dir-n {
		font-family: var(--font-display);
		font-weight: 600;
		color: var(--red);
		font-size: 14px;
	}

	/* ---------- close ---------- */
	.cta-final {
		text-align: center;
		margin: 0 clamp(20px, 6vw, 80px) 80px;
		padding: 56px 20px;
	}
	.cta-final h2 {
		font-size: clamp(24px, 3vw, 34px);
	}
	.cta-final .lead {
		margin: 0 auto 22px;
	}
	.cta-final .key {
		background: var(--red-bright);
		border-color: var(--ink);
		color: var(--on-accent);
	}
	.cta-final .key:hover {
		background: var(--red);
	}

	@media (max-width: 880px) {
		.hero,
		.pbx {
			grid-template-columns: 1fr;
		}
		.how .steps {
			grid-template-columns: 1fr;
		}
		.plate {
			padding: 14px 14px 12px;
		}
		.ladder {
			--cols: repeat(4, minmax(0, 1fr)) 10px 114px 102px;
			--tail: 226px;
		}
		.stage {
			font-size: 11px;
			letter-spacing: 0.03em;
		}
		.stage.s2 {
			padding-left: 2px;
		}
		.stage.s3 {
			padding-left: 4px;
		}
		.node {
			width: 8px;
			height: 8px;
			margin-left: -3px;
		}
		.dest {
			font-size: 11px;
			line-height: 1.15;
			flex-direction: column;
			align-items: flex-start;
			gap: 0;
			padding-left: 4px;
			white-space: normal;
		}
		.dest em {
			font-size: 11px;
			letter-spacing: 0.04em;
		}
		.lane .lamp {
			margin-left: 0;
			font-size: 11px;
			letter-spacing: 0.04em;
			padding: 2px 5px;
			gap: 4px;
		}
	}
</style>
