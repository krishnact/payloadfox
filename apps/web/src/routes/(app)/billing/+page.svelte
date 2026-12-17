<script>
	import { onMount } from 'svelte';
	import { billing } from '$lib/api.js';

	let plans = [];
	let sub = null;
	let usage = null;
	let error = '';
	let msg = '';
	let busy = '';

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

	async function load() {
		plans = (await run(() => billing.plans()))?.data ?? [];
		sub = await run(() => billing.subscription());
		usage = (await run(() => billing.usage()))?.data ?? {};
	}

	async function subscribe(code) {
		busy = code;
		await run(() => billing.subscribe(code), `switched to ${code}`);
		busy = '';
		await load();
	}

	function money(cents) {
		if (cents == null) return 'custom';
		return cents === 0 ? 'free' : `$${(cents / 100).toFixed(0)}/mo`;
	}

	onMount(load);
</script>

<h1>Billing &amp; usage</h1>
<p class="lead">
	{#if sub?.provider === 'self-hosted (unlimited)'}
		Self-hosted edition: events are unlimited — no plan quotas apply. Usage is
		tracked for capacity planning.
	{:else}
		Monthly event quota and plan. Switching takes effect immediately.
	{/if}
</p>

{#if error}<p class="status-bad">{error}</p>{/if}
{#if msg}<p class="status-ok">{msg}</p>{/if}

{#if sub}
	<div class="stat-grid">
		<div class="stat">
			<div class="n mono">{sub.plan_code}</div>
			<div class="label">Current plan</div>
		</div>
		<div class="stat">
			<div class="n">{sub.used_this_month}</div>
			<div class="label">Events used this month</div>
		</div>
		<div class="stat">
			<div class="n">{sub.remaining ?? '∞'}</div>
			<div class="label">Remaining before 429</div>
		</div>
		<div class="stat">
			<div class="n">{sub.quota_events_per_month ?? '∞'}</div>
			<div class="label">Monthly quota</div>
		</div>
	</div>
{/if}

<div class="panel">
	<strong>Plans</strong>
	{#if plans.length}
		<table>
			<thead><tr><th>Plan</th><th>Price</th><th>Events/mo</th><th>Destinations</th><th>Retention</th><th></th></tr></thead>
			<tbody>
				{#each plans as p}
					<tr class:row-active={sub?.plan_code === p.code}>
						<td>{p.name}</td>
						<td class="mono">{money(p.price_cents)}</td>
						<td>{p.quota_events_per_month ?? '∞'}</td>
						<td>{p.quota_destinations ?? '∞'}</td>
						<td>{p.quota_retention_days ?? '∞'} days</td>
						<td>
							{#if sub?.plan_code === p.code}
								<span class="lamp green">current</span>
							{:else}
								<button class="small" disabled={busy === p.code} on:click={() => subscribe(p.code)}>
									{busy === p.code ? 'Switching…' : 'Switch'}
								</button>
							{/if}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	{:else}
		<p class="hint">No plans configured.</p>
	{/if}
</div>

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
		<p class="hint">No usage recorded yet.</p>
	{/if}
</div>

<style>
	.hint {
		color: var(--muted);
		font-size: 13px;
	}
	tr.row-active {
		background: rgba(201, 150, 69, 0.08);
	}
</style>
