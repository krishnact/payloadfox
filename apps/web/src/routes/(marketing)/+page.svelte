<script>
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
		'S3 / MinIO'
	];

	const lanes = [
		{ dest: 'payments-api', state: 'green', delay: '0s' },
		{ dest: 'warehouse-sync', state: 'amber', delay: '0.6s' },
		{ dest: 'on-call-slack', state: 'green', delay: '1.1s' },
		{ dest: 'internal-billing (tunnel)', state: 'red', delay: '1.6s' }
	];
</script>

<svelte:head>
	<title>PayloadFox — connect everything, route anywhere</title>
</svelte:head>

<section class="hero">
	<div class="hero-copy">
		<div class="kicker">Universal event gateway</div>
		<h1>Every event finds its track.</h1>
		<p class="lead hero-lead">
			PayloadFox takes one webhook in, and routes it to every destination that should see it —
			HTTP, Slack, Kafka, your own database, or a service sitting behind no public port at all.
			Durable, retried, and replayable, down to the attempt.
		</p>
		<div class="hero-ctas">
			<a class="btn" href="/signup">Start a board</a>
			<a class="btn ghost" href="#how">See how it routes</a>
		</div>
		<p class="hero-fine mono">curl -X POST .../v1/sources/&lt;key&gt;/events → 202 accepted</p>
	</div>

	<div class="board panel" aria-label="live routing demonstration, synthetic data">
		<div class="board-head">
			<span class="kicker">Signal board</span>
			<span class="badge">synthetic traffic</span>
		</div>
		<div class="board-source">
			<span class="mono">src_payments</span>
			<span class="lamp green">event received</span>
		</div>
		<div class="board-lanes">
			{#each lanes as lane}
				<div class="lane" style={`--d:${lane.delay}`}>
					<span class="lane-dest mono">{lane.dest}</span>
					<span class="wire" />
					<span class="lamp {lane.state}">
						{lane.state === 'green' ? 'delivered' : lane.state === 'amber' ? 'retrying' : 'dead letter'}
					</span>
				</div>
			{/each}
		</div>
	</div>
</section>

<section class="how" id="how">
	<div class="kicker">How it routes</div>
	<h2>Three moves, every time.</h2>
	<div class="steps">
		<div class="panel step">
			<span class="step-n">01</span>
			<h3>Ingest</h3>
			<p>
				A source posts raw JSON. PayloadFox verifies its signature, stores the untouched body in
				one transaction with an outbox row, and answers <code>202</code> before anything downstream
				runs.
			</p>
		</div>
		<div class="panel step">
			<span class="step-n">02</span>
			<h3>Route</h3>
			<p>
				Routes match on type, subject, or payload — fan-out, conditional, or filtered — and resolve
				every enabled destination independently. One broken destination never blocks another.
			</p>
		</div>
		<div class="panel step">
			<span class="step-n">03</span>
			<h3>Deliver</h3>
			<p>
				Each delivery retries with backoff and jitter, lands in a dead letter queue on exhaustion,
				and stays replayable — single, batched, or by time range — for as long as retention allows.
			</p>
		</div>
	</div>
</section>

<section class="tunnel">
	<div class="tunnel-copy">
		<div class="kicker">The private track</div>
		<h2>Reach inside the network, without opening it up.</h2>
		<p class="lead">
			Most gateways need your destination to be publicly reachable. PayloadFox's tunnel agent runs
			inside your network, dials <em>out</em> over TLS, and holds a persistent mTLS stream — no
			inbound port, ever. It can only reach the service aliases you explicitly registered; arbitrary
			TCP is refused.
		</p>
		<ul class="tunnel-facts">
			<li>Outbound-only connection — nothing listens on your side.</li>
			<li>Per-service allowlist, not network-wide access.</li>
			<li>Certificates revoke instantly; a dropped agent reconnects on its own.</li>
		</ul>
	</div>
	<div class="panel tunnel-diagram" aria-hidden="true">
		<div class="td-row"><span class="badge">cloud router</span><span class="wire wire-in" /></div>
		<div class="td-tunnel">
			<span class="mono">outbound TLS · mTLS stream</span>
		</div>
		<div class="td-row"><span class="wire wire-out" /><span class="badge">your network</span></div>
		<div class="td-services">
			<span class="lamp green">billing-internal</span>
			<span class="lamp green">db-primary</span>
			<span class="lamp grey">arbitrary tcp — refused</span>
		</div>
	</div>
</section>

<section class="connectors">
	<div class="kicker">Destinations</div>
	<h2>Fourteen ways out, one way in.</h2>
	<div class="chip-grid">
		{#each connectors as c}
			<span class="chip mono">{c}</span>
		{/each}
	</div>
</section>

<section class="cta-final panel">
	<h2>Your first event is one request away.</h2>
	<p class="lead">No credit card. A production environment is waiting the moment you sign up.</p>
	<a class="btn" href="/signup">Start a board →</a>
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
