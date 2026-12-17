<script>
	import { onMount } from 'svelte';
	import { obs } from '$lib/api.js';

	let events = [];
	let error = '';
	let msg = '';

	let selectedEvent = null;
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
		selectedEvent = ev;
		selectedDelivery = null;
		attempts = [];
		const body = await run(() => obs.eventDeliveries(ev.id));
		deliveries = body?.data ?? [];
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

<h1>Events &amp; deliveries</h1>
<p class="lead">Every event this environment received, and what happened on the way out.</p>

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
							<td>{new Date(ev.received_at).toLocaleString()}</td>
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
			<p class="hint">No deliveries matched for this event.</p>
		{/if}

		{#if selectedDelivery}
			<h3 style="margin-top: 18px">Attempt history</h3>
			{#if attempts.length}
				<table>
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

<style>
	.split {
		display: grid;
		grid-template-columns: 1.1fr 1fr;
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
		background: rgba(201, 150, 69, 0.12);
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
	@media (max-width: 960px) {
		.split {
			grid-template-columns: 1fr;
		}
	}
</style>
