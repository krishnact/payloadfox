<script>
	import { onMount } from 'svelte';
	import { inv } from '$lib/api.js';
	import { activeEnvironmentId } from '$lib/session.js';
	import { CONNECTORS } from '$lib/connector-schemas.js';
	import Icon from './Icon.svelte';

	let sources = [];
	let routes = [];
	let routeDetails = {};
	let destinations = [];
	let loading = true;
	let error = '';
	let expanded = '';
	let lastEnv = '';

	$: if ($activeEnvironmentId && $activeEnvironmentId !== lastEnv) {
		lastEnv = $activeEnvironmentId;
		load();
	}

	async function load() {
		loading = true;
		error = '';
		try {
			const [s, r, d] = await Promise.all([
				inv.listSources(),
				inv.listRoutes(),
				inv.listDestinations()
			]);
			sources = s?.data ?? [];
			routes = r?.data ?? [];
			destinations = d?.data ?? [];
			const details = await Promise.all(
				routes.map((rt) => inv.getRoute(rt.id).catch(() => null))
			);
			routeDetails = Object.fromEntries(details.filter(Boolean).map((rt) => [rt.id, rt]));
		} catch (e) {
			error = e.message;
		} finally {
			loading = false;
		}
	}


	function toggle(key) {
		expanded = expanded === key ? '' : key;
	}
	function condChips(conds) {
		if (!Array.isArray(conds) || !conds.length) return ['matches every event'];
		return conds.map(
			(c) =>
				`${c.field || '?'} ${c.operator}${c.value !== undefined ? ' ' + (Array.isArray(c.value) ? c.value.join(', ') : c.value) : ''}`
		);
	}
	function sourceIcon(s) {
		return (s.source_type ?? 'webhook') === 'webhook' ? 'webhook' : 'globe';
	}
	function summary(d) {
		return d?.target_summary || '';
	}
	$: routedDestKeys = new Set(
		Object.values(routeDetails).flatMap((d) =>
			(d?.destination_refs ?? []).map((x) => x.public_key ?? x.id)
		)
	);
	$: unrouted = routes.length ? destinations.filter((d) => !routedDestKeys.has(d.public_key) && !routedDestKeys.has(d.id)) : [];
</script>

<div class="panel board-panel">
	<div class="board-head">
		<div>
			<strong>Live routing board</strong>
			<span class="head-note">Sources {sources.length} → Routes {routes.length} → Destinations {destinations.length}</span>
		</div>
		<div class="board-legend">
			<span><i class="lg-src"></i> source</span>
			<span><i class="lg-route"></i> route / condition</span>
			<span><i class="lg-dest"></i> destination</span>
			<button class="ghost small" type="button" on:click={load} title="Refresh flow">
				<Icon name="overview" size={12} /> Refresh
			</button>
		</div>
	</div>

	{#if error}<p class="status-bad">{error}</p>{/if}
	{#if loading && !sources.length}
		<p class="hint">Loading flow…</p>
	{:else if !sources.length}
		<div class="empty board-empty">
			<strong>No flow yet</strong>
			Start by creating a source — the board draws webhook → route → destination as soon as they exist.
			<div class="empty-actions"><a class="btn small primary" href="/sources">Create a source</a></div>
		</div>
	{:else}
		<div class="flow-groups">
			{#each sources as s (s.id ?? s.ID)}
				{@const sid = s.id ?? s.ID}
				{@const srcRoutes = routes.filter((r) => r.source_id === sid)}
				<div class="source-group">
					<div class="source-col">
						<button
							type="button"
							class="node-card source-node"
							class:open={expanded === 'src:' + sid}
							on:click={() => toggle('src:' + sid)}
						>
							<span class="node-top">
								<Icon name={sourceIcon(s)} size={17} badge />
								<span class="node-title">
									<strong>{s.name}</strong>
									<em>source · {s.source_type ?? 'webhook'}</em>
								</span>
								<Icon name="chevron" size={13} />
							</span>
							<span class="node-tags">
								<span class="pill">{(s.allowed_methods ?? []).length ? (s.allowed_methods ?? []).join(' · ') : 'any method'}</span>
								<span class="pill {((s.auth_type ?? 'none') !== 'none') ? 'blue' : ''}">{(s.auth_type ?? 'none') === 'none' ? 'no auth' : 'auth: ' + s.auth_type}</span>
								{#if (s.signature_type ?? 'none') !== 'none'}<span class="pill blue">sig: {s.signature_type}</span>{/if}
							</span>
							<span class="node-host mono">{s.endpoint_key}</span>
						</button>
						{#if expanded === 'src:' + sid}
							<div class="node-detail">
								<dl class="kv-list">
									<dt>Ingest URL</dt>
									<dd class="mono">/v1/sources/{s.endpoint_key}/events</dd>
									<dt>Auth</dt>
									<dd>{s.auth_type ?? 'none'}</dd>
									<dt>Signature</dt>
									<dd>{s.signature_type ?? 'none'}</dd>
									<dt>Routes</dt>
									<dd>{srcRoutes.length} attached</dd>
								</dl>
								<a class="configure-link" href={`/sources?open=${sid}`}>Configure source →</a>
							</div>
						{/if}
					</div>

					<div class="bus-col" class:on={srcRoutes.length > 0} aria-hidden="true">
						{#if srcRoutes.length}
							<span class="bus-wire"></span>
							<span class="bus-pulse"></span>
						{/if}
					</div>

					<div class="route-col">
						{#if srcRoutes.length}
							{#each srcRoutes as r (r.id)}
								{@const det = routeDetails[r.id] ?? null}
								{@const refs = det?.destination_refs ?? []}
								<div class="route-block">
									<button
										type="button"
										class="node-card route-node"
										class:open={expanded === 'rt:' + r.id}
										on:click={() => toggle('rt:' + r.id)}
									>
										<span class="node-top">
											<Icon name="route" size={16} badge />
											<span class="node-title">
												<strong>{r.name}</strong>
												<em>route · {r.destination_mode} · priority {r.priority}</em>
											</span>
											<span class="lamp {r.status === 'enabled' ? 'green' : 'grey'}">{r.status}</span>
											<Icon name="chevron" size={13} />
										</span>
										<span class="cond-row">
											{#each condChips(det?.conditions ?? []) as c}
												<span class="cond-chip">{c}</span>
											{/each}
										</span>
									</button>
									{#if expanded === 'rt:' + r.id}
										<div class="node-detail route-detail">
											<dl class="kv-list">
												<dt>Mode</dt>
												<dd>{r.destination_mode} · {r.match_mode}</dd>
												<dt>Conditions</dt>
												<dd>{condChips(det?.conditions ?? []).join(' AND ')}</dd>
												<dt>Public key</dt>
												<dd class="mono">{r.public_key}</dd>
											</dl>
											<a class="configure-link" href={`/routes?open=${r.id}`}>Configure route →</a>
										</div>
									{/if}

									<div class="dest-rail">
										{#each refs as d (d.public_key ?? d.id)}
											{@const full = destinations.find((x) => x.public_key === d.public_key || x.id === d.id)}
											<div class="dest-item">
												<button
													type="button"
													class="node-card dest-node"
													class:open={expanded === 'dst:' + (d.id ?? d.public_key)}
													on:click={() => toggle('dst:' + (d.id ?? d.public_key))}
												>
													<Icon name={d.destination_type} size={15} badge />
													<span class="node-title">
														<strong>{d.name}</strong>
														<em>
															{CONNECTORS[d.destination_type]?.label ?? d.destination_type}
															{summary(d) ? ' · ' + summary(d) : ''}
														</em>
													</span>
													<span class="lamp {(d.status ?? 'enabled') === 'enabled' ? 'green' : 'grey'}">{d.status ?? 'enabled'}</span>
												</button>
												{#if expanded === 'dst:' + (d.id ?? d.public_key)}
													<div class="node-detail dest-detail">
														<dl class="kv-list">
															<dt>Product</dt>
															<dd>{CONNECTORS[d.destination_type]?.label ?? d.destination_type}</dd>
															<dt>Host / target</dt>
															<dd class="mono">{summary(d) || full?.target_summary || '—'}</dd>
															<dt>Order</dt>
															<dd>{d.execution_order + 1} · {d.is_enabled ? 'enabled' : 'disabled'}</dd>
														</dl>
														<a class="configure-link" href={`/destinations?open=${d.id ?? full?.id ?? d.public_key}`}>Configure destination →</a>
													</div>
												{/if}
											</div>
										{:else}
											<span class="dest-none">No enabled destinations on this route yet. <a href={`/routes?open=${r.id}`}>Edit route</a></span>
										{/each}
									</div>
								</div>
							{/each}
						{:else}
							<div class="no-route">
								<span class="hint">This source has no route yet — events are stored but not delivered.</span>
								<a class="btn small" href="/routes">Create a route</a>
							</div>
						{/if}
					</div>
				</div>
			{/each}
		</div>

		{#if unrouted.length}
			<div class="unrouted">
				<span class="uncap">Not on a route yet</span>
				<div class="unrouted-list">
					{#each unrouted as d (d.id)}
						<a class="unrouted-card" href={`/destinations?open=${d.id}`}>
							<Icon name={d.destination_type} size={14} />
							<span>{d.name}</span>
							<em>{CONNECTORS[d.destination_type]?.label ?? d.destination_type}{d.target_summary ? ' · ' + d.target_summary : ''}</em>
						</a>
					{/each}
				</div>
			</div>
		{/if}
	{/if}
</div>

<script module>
	export function summary(d) {
		return d?.target_summary || '';
	}
</script>

<style>
	.board-panel {
		padding: 18px 20px 20px;
	}
	.board-head {
		display: flex;
		justify-content: space-between;
		align-items: flex-start;
		gap: 10px 16px;
		flex-wrap: wrap;
		padding-bottom: 12px;
		margin-bottom: 14px;
		border-bottom: 1.5px solid var(--ink);
	}
	.board-head strong {
		display: block;
		font-family: var(--font-type);
		font-size: 12px;
		font-weight: 700;
		letter-spacing: 0.1em;
		text-transform: uppercase;
		margin-bottom: 3px;
	}
	.board-legend {
		display: flex;
		align-items: center;
		gap: 12px;
		flex-wrap: wrap;
		font-family: var(--font-type);
		font-size: 9.5px;
		font-weight: 700;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		color: var(--muted);
	}
	.board-legend span {
		display: inline-flex;
		align-items: center;
		gap: 5px;
	}
	.board-legend i {
		display: inline-block;
		width: 8px;
		height: 8px;
	}
	.lg-src {
		background: var(--ink);
	}
	.lg-route {
		background: var(--red-bright);
	}
	.lg-dest {
		background: var(--green);
	}
	.board-legend button {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		padding: 4px 7px;
		font-size: 9.5px;
	}
	.hint {
		color: var(--muted);
		font-size: 12.5px;
		margin: 0;
	}
	.board-empty {
		margin: 8px 0 0;
	}
	.empty-actions {
		margin-top: 12px;
	}
	.flow-groups {
		display: flex;
		flex-direction: column;
		gap: 22px;
	}
	.source-group {
		display: grid;
		grid-template-columns: minmax(210px, 260px) 44px minmax(0, 1fr);
		align-items: start;
	}
	.source-col {
		min-width: 0;
	}
	.bus-col {
		position: relative;
		align-self: stretch;
		min-height: 64px;
	}
	.bus-wire {
		position: absolute;
		left: 0;
		right: 50%;
		top: 30px;
		height: 2px;
		background: var(--ink);
	}
	.bus-col.on::before {
		content: '';
		position: absolute;
		left: 50%;
		top: 30px;
		bottom: 42px;
		width: 2px;
		margin-left: -1px;
		background: var(--ink);
	}
	.bus-pulse {
		position: absolute;
		left: 50%;
		top: 30px;
		width: 8px;
		height: 8px;
		margin-left: -4px;
		border-radius: 50%;
		background: var(--red-bright);
		box-shadow: 0 0 0 3px var(--red-dim);
		animation: bus-run 3.2s steps(12, end) infinite;
	}
	@keyframes bus-run {
		0% {
			top: 26px;
			opacity: 0;
		}
		10% {
			opacity: 1;
		}
		82% {
			top: calc(100% - 34px);
			opacity: 1;
		}
		100% {
			top: calc(100% - 34px);
			opacity: 0;
		}
	}
	.route-col {
		display: flex;
		flex-direction: column;
		gap: 14px;
		min-width: 0;
	}
	.route-block {
		position: relative;
		min-width: 0;
	}
	.route-block::before {
		content: '';
		position: absolute;
		left: -22px;
		top: 26px;
		width: 22px;
		height: 2px;
		background: var(--ink);
	}
	.route-block::after {
		content: '';
		position: absolute;
		left: -6px;
		top: 22px;
		width: 0;
		height: 0;
		border-left: 5px solid var(--ink);
		border-top: 4px solid transparent;
		border-bottom: 4px solid transparent;
	}
	.node-card {
		display: flex;
		flex-direction: column;
		gap: 7px;
		width: 100%;
		text-align: left;
		text-transform: none;
		letter-spacing: 0;
		font-family: var(--font-body);
		font-weight: 400;
		padding: 10px 11px;
		background: var(--field);
		border: 1.5px solid var(--line-strong);
		border-radius: var(--radius-lg);
		color: var(--ink);
		cursor: pointer;
		transition: transform 0.14s, border-color 0.14s, box-shadow 0.14s;
	}
	.node-card:hover {
		border-color: var(--ink);
		transform: translateY(-1px);
		background: var(--field);
	}
	.node-card.open {
		border-color: var(--red);
		box-shadow: var(--shadow-plate);
	}
	.source-node {
		border-left: 3px solid var(--ink);
	}
	.route-node {
		border-left: 3px solid var(--red-bright);
	}
	.dest-node {
		border-left: 3px solid var(--green);
	}
	.node-top {
		display: flex;
		align-items: center;
		gap: 8px;
		width: 100%;
	}
	.node-title {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 1px;
	}
	.node-title strong {
		font-family: var(--font-display);
		font-size: 14px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.03em;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.node-title em {
		font-style: normal;
		font-family: var(--font-type);
		font-size: 9.5px;
		font-weight: 700;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		color: var(--muted);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.node-tags {
		display: flex;
		flex-wrap: wrap;
		gap: 4px;
	}
	.node-host {
		font-size: 10px;
		color: var(--muted);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.cond-row {
		display: flex;
		flex-wrap: wrap;
		gap: 4px;
	}
	.cond-chip {
		font-family: var(--font-mono);
		font-size: 10px;
		padding: 2px 5px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--paper-2);
		color: var(--ink-dim);
	}
	.node-detail {
		margin-top: 6px;
		padding: 10px 11px;
		border: 1px dashed var(--line-strong);
		border-radius: var(--radius);
		background: var(--paper-2);
		animation: pf-rise 0.16s ease both;
	}
	.node-detail .kv-list {
		font-size: 12px;
	}
	.configure-link {
		display: inline-block;
		margin-top: 8px;
		font-family: var(--font-type);
		font-size: 10.5px;
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
		color: var(--red);
		text-decoration: underline;
		text-underline-offset: 3px;
	}
	.dest-rail {
		margin: 8px 0 0 16px;
		padding-left: 18px;
		border-left: 2px solid var(--line-strong);
		display: flex;
		flex-direction: column;
		gap: 7px;
	}
	.dest-item {
		position: relative;
	}
	.dest-item::before {
		content: '';
		position: absolute;
		left: -18px;
		top: 22px;
		width: 18px;
		height: 2px;
		background: var(--line-strong);
	}
	.dest-item::after {
		content: '';
		position: absolute;
		left: -6px;
		top: 19px;
		width: 0;
		height: 0;
		border-left: 5px solid var(--line-strong);
		border-top: 3px solid transparent;
		border-bottom: 3px solid transparent;
	}
	.dest-node {
		flex-direction: row;
		align-items: center;
		gap: 9px;
		padding: 8px 10px;
	}
	.dest-node .lamp {
		margin-left: auto;
		filter: saturate(0.85);
	}
	.dest-none {
		font-size: 12px;
		color: var(--muted);
	}
	.dest-none a {
		color: var(--red);
	}
	.no-route {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 14px;
		border: 1px dashed var(--line-strong);
		border-radius: var(--radius-lg);
		background: var(--paper-2);
	}
	.unrouted {
		margin-top: 18px;
		padding-top: 12px;
		border-top: 1px dashed var(--line-strong);
	}
	.uncap {
		font-family: var(--font-type);
		font-size: 10px;
		font-weight: 700;
		letter-spacing: 0.08em;
		text-transform: uppercase;
		color: var(--muted);
	}
	.unrouted-list {
		display: flex;
		flex-wrap: wrap;
		gap: 7px;
		margin-top: 7px;
	}
	.unrouted-card {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		padding: 6px 9px;
		border: 1px dashed var(--line-strong);
		border-radius: var(--radius);
		background: var(--field);
		font-family: var(--font-mono);
		font-size: 11.5px;
		color: var(--ink);
	}
	.unrouted-card em {
		font-style: normal;
		font-family: var(--font-type);
		font-size: 9.5px;
		text-transform: uppercase;
		color: var(--muted);
	}
	.unrouted-card:hover {
		border-color: var(--red);
		text-decoration: none;
	}
	@media (max-width: 860px) {
		.source-group {
			grid-template-columns: 1fr;
			gap: 0;
		}
		.bus-col {
			height: 26px;
			min-height: 26px;
		}
		.bus-wire {
			display: none;
		}
		.bus-col.on::before {
			left: 20px;
			top: 0;
			bottom: 0;
		}
		.bus-pulse {
			left: 20px;
			top: 2px;
			animation: none;
		}
		.route-col {
			margin-left: 20px;
			padding-left: 18px;
			border-left: 2px solid var(--ink);
		}
		.route-block::before,
		.route-block::after {
			display: none;
		}
	}
</style>
