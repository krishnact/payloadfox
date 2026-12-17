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

	// switchPlan records intent immediately (free downgrades / manual fallback
	// where no payment provider is configured for the plan).
	async function switchPlan(code) {
		busy = code;
		await run(() => billing.subscribe(code), `switched to ${code}`);
		busy = '';
		await load();
	}

	// checkout sends the browser to the provider-hosted payment page. On return
	// the signed webhook activates the plan; the row refreshes on next load.
	async function checkout(provider, code) {
		busy = provider + ':' + code;
		error = '';
		msg = '';
		try {
			const out = provider === 'doku' ? await billing.checkoutDoku(code) : await billing.checkoutStripe(code);
			if (out?.url) {
				window.location.href = out.url;
				return;
			}
			error = 'no checkout url returned';
		} catch (e) {
			error = e.message;
		}
		busy = '';
	}

	// A paid plan is "checkout-able" on a rail only when both the deployment
	// enables that provider and the plan carries a price on it.
	function canStripe(p) {
		return sub?.stripe_enabled && p.stripe_available;
	}
	function canDoku(p) {
		return sub?.doku_enabled && p.doku_available;
	}
	function isPaid(p) {
		return (p.price_cents ?? 0) > 0 || (p.price_idr ?? 0) > 0;
	}

	function money(cents) {
		if (cents == null) return '';
		return cents === 0 ? '' : `$${(cents / 100).toFixed(0)}/mo`;
	}
	function rupiah(r) {
		if (r == null || r === 0) return '';
		return `Rp ${r.toLocaleString('id-ID')}/mo`;
	}
	function priceLabel(p) {
		const parts = [money(p.price_cents), rupiah(p.price_idr)].filter(Boolean);
		const s = parts.join(' · ');
		return s || 'free';
	}

	onMount(load);
</script>

<h1>Billing &amp; usage</h1>
<p class="lead">
	{#if sub?.provider === 'self-hosted (unlimited)'}
		Self-hosted edition: events are unlimited — no plan quotas apply. Usage is
		tracked for capacity planning.
	{:else}
		Monthly event quota and plan. Paid plans check out on the provider's
		hosted page (Stripe or Doku) and activate once payment is confirmed;
		free downgrades switch immediately.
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
						<td class="mono">{priceLabel(p)}</td>
						<td>{p.quota_events_per_month ?? '∞'}</td>
						<td>{p.quota_destinations ?? '∞'}</td>
						<td>{p.quota_retention_days ?? '∞'} days</td>
						<td>
							{#if sub?.plan_code === p.code}
								<span class="lamp green">current</span>
							{:else if isPaid(p) && (canStripe(p) || canDoku(p))}
								{#if canStripe(p)}
									<button class="small" disabled={busy === 'stripe:' + p.code} on:click={() => checkout('stripe', p.code)}>
										{busy === 'stripe:' + p.code ? 'Redirecting…' : 'Subscribe · Stripe $'}
									</button>
								{/if}
								{#if canDoku(p)}
									<button class="small" disabled={busy === 'doku:' + p.code} on:click={() => checkout('doku', p.code)}>
										{busy === 'doku:' + p.code ? 'Redirecting…' : 'Subscribe · Doku Rp'}
									</button>
								{/if}
							{:else}
								<!-- free plans (and cloud setups without provider keys) switch instantly -->
								<button class="small" disabled={busy === p.code} on:click={() => switchPlan(p.code)}>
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
