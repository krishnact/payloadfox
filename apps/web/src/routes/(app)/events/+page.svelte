<script>
	import { onDestroy, onMount } from 'svelte';
	import { obs } from '$lib/api.js';
	import CopyButton from '$lib/components/CopyButton.svelte';

	let events = [];
	let error = '';
	let msg = '';

	let selectedEvent = null;
	let generation = 0;
	let refreshTimer;
	let loading = false;
	let loadFailed = false;

	onDestroy(() => {
		generation++;
		clearTimeout(refreshTimer);
	});
	let eventDetail = null;
	let deliveries = [];
	let selectedDelivery = null;
	let attempts = [];

	const STATUS_LAMP = {
		succeeded: 'green',
		delivered: 'green',
		routed: 'green',
		pending: 'amber',
		inflight: 'amber',
		retrying: 'amber',
		received: 'grey',
		processing: 'grey',
		dead_letter: 'red',
		failed: 'red',
		expired: 'red',
		cancelled: 'grey'
	};
	const lamp = (s) => STATUS_LAMP[s] ?? 'grey';
	const attemptOk = (a) =>
		!a.error_code && a.response_status != null && a.response_status >= 200 && a.response_status < 300;
	const REPLAYABLE = new Set(['dead_letter', 'succeeded']);

	async function run(fn, okMsg) {
		error = '';
		msg = '';
		try {
			const out = await fn();
			if (okMsg) msg = okMsg;
			return out;
		} catch (e) {
			error = e.message;
			return null;
		}
	}

	async function loadEvents() {
		const body = await run(() => obs.listEvents());
		events = body?.data ?? [];
	}

	async function openEvent(ev) {
		clearTimeout(refreshTimer);
		const request = ++generation;
		error = '';
		loading = true;
		loadFailed = false;
		selectedEvent = ev;
		deliveries = [];
		eventDetail = null;
		selectedDelivery = null;
		attempts = [];
		await refreshEvent(ev, request);
	}

	async function refreshEvent(ev, request) {
		try {
			// Read routing state first. Once published, the delivery rows are committed.
			const detail = await obs.getEvent(ev.id);
			if (request !== generation) return;
			eventDetail = detail;
			if (detail.routing_pending) {
				refreshTimer = setTimeout(() => refreshEvent(ev, request), 3000);
				return;
			}
			loading = true;
			const body = await obs.eventDeliveries(ev.id);
			if (request === generation) deliveries = body.data ?? [];
		} catch (e) {
			if (request !== generation) return;
			loadFailed = true;
			error = e.message;
		} finally {
			if (request === generation) loading = false;
		}
	}

	async function openDelivery(d) {
		selectedDelivery = d;
		const body = await run(() => obs.deliveryAttempts(d.id));
		attempts = body?.data ?? [];
	}

	async function replayOne(d) {
		const out = await run(() => obs.replayDelivery(d.id), 'replay queued');
		if (out && selectedEvent) await openEvent(selectedEvent);
	}

	onMount(loadEvents);
</script>

<div class="page-head">
	<div>
		<h1>Events &amp; deliveries</h1>
		<p class="lead">Every event this environment received, and what happened on the way out.</p>
	</div>
</div>

{#if error}<p class="status-bad">{error}</p>{/if}
{#if msg}<p class="status-ok">{msg}</p>{/if}

<div class="split">
	<div class="panel col">
		<strong>Events</strong>
		{#if events.length}
			<table>
				<thead><tr><th>Type</th><th>Subject</th><th>Status</th><th>Received</th></tr></thead>
				<tbody>
					{#each events as ev}
						<tr
							class:row-sel={selectedEvent?.id === ev.id}
							on:click={() => openEvent(ev)}
						>
							<td class="mono">{ev.event_type}</td>
							<td class="mono">{ev.subject || '—'}</td>
							<td><span class="lamp {lamp(ev.processing_status)}">{ev.processing_status}</span></td>
							<td class="when">{new Date(ev.received_at).toLocaleString()}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		{:else}
			<div class="empty"><strong>No events yet</strong>Send one to a source's ingest URL to see it here.</div>
		{/if}
	</div>

	<div class="panel col">
		<strong>Deliveries</strong>
		{#if !selectedEvent}
			<p class="hint">Select an event to see where it was routed.</p>
		{:else if loadFailed}
			<p class="hint">Cannot load deliveries. Select the event to retry.</p>
		{:else if loading}
			<p class="hint">Checking deliveries…</p>
		{:else if eventDetail?.routing_pending}
			<p class="hint" role="status">Awaiting route evaluation. Checking every 3 seconds…</p>
		{:else if deliveries.length}
			<table>
				<thead><tr><th>Destination</th><th>Status</th><th>Attempts</th><th></th></tr></thead>
				<tbody>
					{#each deliveries as d}
						<tr class:row-sel={selectedDelivery?.id === d.id}>
							<td class="mono small">{d.destination_id.slice(0, 8)}</td>
							<td><span class="lamp {lamp(d.status)}">{d.status}</span></td>
							<td>{d.attempt_count}</td>
							<td class="actions">
								<button class="ghost small" on:click={() => openDelivery(d)}>Attempts</button>
								{#if REPLAYABLE.has(d.status)}
									<button class="small" on:click={() => replayOne(d)}>Replay</button>
								{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		{:else}
			<p class="hint">{eventDetail?.routing_pending === false ? 'Routing complete. No deliveries were created.' : 'No deliveries recorded yet.'}</p>
		{/if}

		{#if selectedDelivery}
			<h3 style="margin-top: 18px">Attempt history</h3>
			{#if attempts.length}
				<div class="calllog" aria-hidden="true">
					{#each attempts as a}
						<span class="log-node {attemptOk(a) ? 'ok' : 'bad'}">{a.attempt_number}</span>
					{/each}
				</div>
				<table class="attempts">
					<thead><tr><th>#</th><th>Response</th><th>Latency</th><th>Error</th></tr></thead>
					<tbody>
						{#each attempts as a}
							<tr>
								<td>{a.attempt_number}</td>
								<td class="mono">{a.response_status ?? '—'}</td>
								<td>{a.latency_ms != null ? `${a.latency_ms}ms` : '—'}</td>
								<td class="mono small">{a.error_message || a.error_code || '—'}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			{:else}
				<p class="hint">No attempts recorded yet.</p>
			{/if}
		{/if}
	</div>
</div>

{#if selectedEvent}
	<div class="panel payload-panel">
		<div class="payload-head">
			<strong>Event payload · {selectedEvent.event_type}{selectedEvent.subject ? ' · ' + selectedEvent.subject : ''}</strong>
			<div class="toolbar">
				<span class="pill">{selectedEvent.id?.slice(0, 8)}</span>
				<CopyButton text={JSON.stringify(eventDetail?.raw_payload ?? {}, null, 2)} label="Copy JSON" small />
			</div>
		</div>
		{#if eventDetail}
			<dl class="kv-list" style="margin-bottom: 10px">
				<dt>Received</dt><dd>{new Date(eventDetail.received_at).toLocaleString()}</dd>
				<dt>Correlation</dt><dd class="mono">{eventDetail.correlation_id || '—'}</dd>
				<dt>Status</dt><dd><span class="lamp {lamp(eventDetail.processing_status)}">{eventDetail.routing_pending ? 'Awaiting routing' : eventDetail.processing_status}</span></dd>
			</dl>
			<pre class="payload-json">{JSON.stringify(eventDetail.raw_payload ?? {}, null, 2)}</pre>
			{#if eventDetail.normalized_payload && Object.keys(eventDetail.normalized_payload).length}
				<details class="norm">
					<summary>Normalized envelope</summary>
					<pre class="payload-json">{JSON.stringify(eventDetail.normalized_payload, null, 2)}</pre>
				</details>
			{/if}
		{:else}
			<p class="hint">{loadFailed ? 'Payload unavailable.' : 'Loading payload…'}</p>
		{/if}
	</div>
{/if}

<style>
	.split {
		display: grid;
		grid-template-columns: 1.25fr 1fr;
		gap: 16px;
		align-items: start;
	}
	.col {
		margin: 0;
	}
	tbody tr {
		cursor: pointer;
	}
	tr.row-sel {
		background: var(--amber-dim);
	}
	.when {
		white-space: nowrap;
		font-variant-numeric: tabular-nums;
		font-size: 12.5px;
	}
	.calllog {
		display: flex;
		align-items: center;
		gap: 16px;
		padding: 6px 4px 12px;
	}
	.log-node {
		position: relative;
		width: 24px;
		height: 24px;
		border-radius: 50%;
		display: grid;
		place-items: center;
		font-family: var(--font-mono);
		font-size: 11px;
		font-weight: 700;
		border: 2px solid var(--ink);
		background: var(--paper-1);
		color: var(--ink);
	}
	.log-node:not(:last-child)::after {
		content: '';
		position: absolute;
		left: calc(100% + 2px);
		top: 50%;
		width: 16px;
		height: 2px;
		margin-top: -1px;
		background: var(--line-strong);
	}
	.attempts th:nth-child(1),
	.attempts td:nth-child(1) {
		width: 26px;
		padding-right: 4px;
	}
	.attempts th:nth-child(2),
	.attempts td:nth-child(2),
	.attempts th:nth-child(3),
	.attempts td:nth-child(3) {
		width: 1%;
		white-space: nowrap;
		padding-left: 8px;
		padding-right: 8px;
	}
	.attempts td:nth-child(4) {
		font-size: 11.5px;
		line-height: 1.35;
		overflow-wrap: anywhere;
	}
	.log-node.ok {
		background: var(--green-dim);
		border-color: var(--green);
		color: var(--green);
	}
	.log-node.bad {
		background: var(--red-dim);
		border-color: var(--red);
		color: var(--red);
	}
	.hint {
		color: var(--muted);
		font-size: 13px;
	}
	.actions {
		display: flex;
		gap: 6px;
	}
	.mono.small {
		font-size: 11px;
	}
	.payload-panel {
		margin-top: 16px;
	}
	.payload-head {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 10px;
		flex-wrap: wrap;
		margin-bottom: 10px;
	}
	.payload-head strong {
		margin-bottom: 0;
	}
	.payload-json {
		margin: 0;
		background: var(--field);
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		padding: 10px 12px;
		font-family: var(--font-mono);
		font-size: 12px;
		line-height: 1.5;
		overflow-x: auto;
		max-height: 320px;
		color: var(--ink);
	}
	.norm {
		margin-top: 10px;
	}
	.norm summary {
		cursor: pointer;
		font-family: var(--font-type);
		font-size: 10.5px;
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
		color: var(--muted);
		margin-bottom: 6px;
	}
	@media (max-width: 960px) {
		.split {
			grid-template-columns: 1fr;
		}
	}
</style>
