<script>
	import { onMount } from 'svelte';
	import { API_BASE, billing, inv } from '$lib/api.js';
	import { activeEnvironmentId, environments } from '$lib/session.js';
	import Icon from '$lib/components/Icon.svelte';
	import CopyButton from '$lib/components/CopyButton.svelte';
	import FlowBoard from '$lib/components/FlowBoard.svelte';

	let health = 'checking…';
	let ready = 'checking…';
	let usage = null;
	let sourceCount = null;
	let error = '';

	$: endpointSample = `curl -X POST ${API_BASE}/v1/sources/<endpoint_key>/events \
  -H 'Content-Type: application/json' \
  -H 'X-PayloadFox-Event-Type: payment.settlement' \
  -H 'Idempotency-Key: pay-1' \
  -d '{"order_id":"ORDER-123"}'`;

	async function refresh() {
		try {
			const h = await fetch(`${API_BASE}/healthz`);
			health = h.ok ? 'up' : `http ${h.status}`;
		} catch {
			health = 'unreachable';
		}
		try {
			const r = await fetch(`${API_BASE}/readyz`);
			ready = r.ok ? 'ready' : `http ${r.status}`;
		} catch {
			ready = 'unreachable';
		}
		try {
			usage = (await billing.usage()).data;
		} catch (e) {
			error = e.message;
		}
		try {
			sourceCount = (await inv.listSources()).data?.length ?? 0;
		} catch {
			sourceCount = null;
		}
	}

	onMount(refresh);
</script>

<div class="page-head">
	<div>
		<h1>Overview</h1>
		<p class="lead">Universal event gateway — connect everything, route anywhere.</p>
	</div>
	<div class="head-actions">
		<span class="head-note">Signal board</span>
		<button class="ghost small" on:click={refresh}><Icon name="overview" size={12} /> Refresh health</button>
	</div>
</div>

<div class="stat-grid">
	<div class="stat">
		<div class="n"><span class="lamp {health === 'up' ? 'green' : 'red'}">{health}</span></div>
		<div class="label">API health</div>
	</div>
	<div class="stat">
		<div class="n"><span class="lamp {ready === 'ready' ? 'green' : 'red'}">{ready}</span></div>
		<div class="label">Database</div>
	</div>
	<div class="stat">
		<div class="n">{sourceCount ?? '—'}</div>
		<div class="label">Sources in this environment's org</div>
	</div>
	<div class="stat">
		<div class="n">{usage?.incoming_events ?? 0}</div>
		<div class="label">Incoming events (30d)</div>
	</div>
</div>

{#if error}<p class="status-bad">{error}</p>{/if}

<FlowBoard />

{#if !$environments.length}
	<div class="empty" style="margin-top: 16px">
		<strong>No environments yet</strong>
		Create a project and an environment in Settings before adding sources.
		<div style="margin-top: 12px"><a class="btn small" href="/settings">Go to settings →</a></div>
	</div>
{:else}
	<div class="panel" style="margin-top: 16px">
		<strong>Send your first event</strong>
		<p class="lead" style="margin-bottom: 10px">
			Current environment: <code
				>{$environments.find((e) => e.ID === $activeEnvironmentId)?.Name ?? '—'}</code
			>. Replace <code>&lt;endpoint_key&gt;</code> with a real source's key from
			<a href="/sources">Sources</a>.
		</p>
		<pre class="mono sample">{endpointSample}</pre>
		<div class="toolbar" style="margin-top: 8px"><CopyButton text={endpointSample} label="Copy curl" small /></div>
	</div>
{/if}

<div class="panel">
	<strong>Usage this month</strong>
	{#if usage && Object.keys(usage).length}
		<table>
			<thead><tr><th>Metric</th><th>Quantity</th></tr></thead>
			<tbody>
				{#each Object.entries(usage) as [metric, n]}
					<tr><td class="mono">{metric}</td><td>{n}</td></tr>
				{/each}
			</tbody>
		</table>
	{:else}
		<p class="lead" style="margin: 0">No usage recorded yet.</p>
	{/if}
</div>

<style>
	.sample {
		white-space: pre-wrap;
		word-break: break-word;
		background: var(--field);
		border: 1px solid var(--line-strong);
		border-radius: 0;
		box-shadow: inset 0 3px 0 var(--red-bright);
		padding: 14px 14px 12px;
		font-size: 12.5px;
		color: var(--ink);
		margin: 0;
	}
</style>
