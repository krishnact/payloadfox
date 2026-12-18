<script>
	import { onMount } from 'svelte';
	import { page } from '$app/stores';
	import { inv } from '$lib/api.js';
	import { CONNECTORS } from '$lib/connector-schemas.js';
	import { iconMeta } from '$lib/icons.js';
	import Icon from '$lib/components/Icon.svelte';
	import SearchSelect from '$lib/components/SearchSelect.svelte';
	import ConditionBuilder from '$lib/components/ConditionBuilder.svelte';

	const MODES = [
		{ value: 'parallel', label: 'Parallel', hint: 'All destinations fire at once; one broken destination never blocks the others.' },
		{ value: 'sequential', label: 'Sequential', hint: 'One at a time in the order below; a permanent failure cancels the rest.' }
	];
	const MATCH_MODES = [
		{ value: 'all_matching', label: 'Every matching route runs', hint: 'All routes on this source whose conditions match create deliveries.' },
		{ value: 'first_match', label: 'First matching route wins', hint: 'Stop after the highest-priority matching route (lowest priority number).' }
	];

	let routes = [];
	let sources = [];
	let destinations = [];
	let loading = true;
	let error = '';
	let msg = '';

	let showCreate = false;
	let sel = null;
	let detail = null;
	let editing = false;

	// shared editor state for create/edit
	let name = '';
	let source = '';
	let conditions = [];
	let selectedDests = [];
	let mode = 'parallel';
	let matchMode = 'all_matching';
	let priority = 100;
	let destQuery = '';

	// dry run
	let testPayload = '{\n  "order_id": "ORDER-123",\n  "status": "paid",\n  "gross_amount": "150000"\n}';
	let testType = 'payment.settlement';
	let testSubject = '';
	let testOut = null;
	let testing = false;

	let dragIdx = null;

	$: sourceOptions = (
		sources.map((s) => ({
			value: s.public_key,
			label: s.name,
			sublabel: `${s.source_type ?? 'webhook'} · ${s.allowed_methods?.length ? s.allowed_methods.join('/') : 'any method'} · ${s.endpoint_key}`,
			icon: (s.source_type ?? 'webhook') === 'webhook' ? 'webhook' : 'globe',
			color: '#a83427'
		}))
	);
	$: destById = Object.fromEntries(destinations.map((d) => [d.public_key, d]));
	$: filteredDests = (() => {
		const q = destQuery.trim().toLowerCase();
		if (!q) return destinations;
		return destinations.filter((d) =>
			`${d.name} ${d.destination_type} ${CONNECTORS[d.destination_type]?.label ?? ''} ${d.target_summary ?? ''}`
				.toLowerCase()
				.includes(q)
		);
	})();
	$: sourceInfo = sources.find((s) => s.public_key === source || s.id === source);
	$: canSave = !!(name.trim() && source && selectedDests.length > 0);

	function flash(text) {
		msg = text;
		setTimeout(() => {
			if (msg === text) msg = '';
		}, 2800);
	}
	async function call(fn, okMsg) {
		error = '';
		if (okMsg) msg = '';
		try {
			const out = await fn();
			if (okMsg) flash(okMsg);
			return out;
		} catch (e) {
			error = e.message;
			return null;
		}
	}

	async function load() {
		loading = true;
		const [r, s, d] = await Promise.all([
			call(() => inv.listRoutes()),
			call(() => inv.listSources()),
			call(() => inv.listDestinations())
		]);
		loading = false;
		routes = r?.data ?? [];
		sources = s?.data ?? [];
		destinations = d?.data ?? [];
	}

	function resetEditor() {
		name = '';
		source = '';
		conditions = [];
		selectedDests = [];
		mode = 'parallel';
		matchMode = 'all_matching';
		priority = 100;
		destQuery = '';
	}
	function startCreate() {
		resetEditor();
		detail = null;
		sel = null;
		editing = true;
		showCreate = true;
	}
	function toggleDest(pub) {
		selectedDests = selectedDests.includes(pub)
			? selectedDests.filter((x) => x !== pub)
			: [...selectedDests, pub];
	}
	function moveDest(i, dir) {
		const j = i + dir;
		if (j < 0 || j >= selectedDests.length) return;
		const next = [...selectedDests];
		[next[i], next[j]] = [next[j], next[i]];
		selectedDests = next;
	}
	function onDragStart(i, e) {
		dragIdx = i;
		e.dataTransfer.effectAllowed = 'move';
		e.dataTransfer.setData('text/plain', String(i));
	}
	function onDrop(i, e) {
		e.preventDefault();
		if (dragIdx === null || dragIdx === i) {
			dragIdx = null;
			return;
		}
		const next = [...selectedDests];
		const [moved] = next.splice(dragIdx, 1);
		next.splice(i, 0, moved);
		selectedDests = next;
		dragIdx = null;
	}

	async function select(id, silent = false) {
		testOut = null;
		const d = await call(() => inv.getRoute(id), silent ? '' : undefined);
		if (!d) return;
		sel = id;
		detail = d;
		showCreate = false;
		editing = false;
		hydrateEditor(d);
	}

	function hydrateEditor(d) {
		name = d.name;
		const src = sources.find((s) => s.id === d.source_id || s.id === d.source?.id);
		source = src?.public_key ?? d.source_id;
		conditions = Array.isArray(d.conditions) ? d.conditions.map((c) => ({ ...c })) : [];
		selectedDests = (d.destination_refs ?? []).map((r) => r.public_key);
		mode = d.destination_mode ?? 'parallel';
		matchMode = d.match_mode ?? 'all_matching';
		priority = d.priority ?? 100;
		destQuery = '';
	}

	function startEdit() {
		hydrateEditor(detail);
		editing = true;
		showCreate = false;
	}

	async function createRoute() {
		const out = await call(
			() =>
				inv.createRoute({
					name,
					source,
					destinations: selectedDests,
					destination_mode: mode,
					match_mode: matchMode,
					priority: Number(priority) || 100,
					conditions
				}),
			'route created'
		);
		if (out) {
			showCreate = false;
			editing = false;
			await load();
			await select(out.id, true);
		}
	}

	async function saveRoute() {
		const out = await call(
			() =>
				inv.patchRoute(sel, {
					name,
					source,
					destinations: selectedDests,
					destination_mode: mode,
					match_mode: matchMode,
					priority: Number(priority) || 100,
					conditions
				}),
			'saved'
		);
		if (out) {
			detail = out;
			editing = false;
			hydrateEditor(out);
			await load();
		}
	}

	async function remove() {
		if (!confirm('Delete this route? Its delivery history is kept separately.')) return;
		const r = await call(() => inv.deleteRoute(sel), 'deleted');
		if (r !== null) {
			sel = null;
			detail = null;
			await load();
		}
	}
	async function toggle() {
		const fn = detail.status === 'enabled' ? () => inv.disableRoute(sel) : () => inv.enableRoute(sel);
		const out = await call(fn, 'toggled');
		if (out) {
			detail = out;
			await load();
		}
	}
	async function testRun() {
		let payload;
		try {
			payload = JSON.parse(testPayload || '{}');
		} catch (e) {
			error = 'sample payload must be valid JSON';
			return;
		}
		testing = true;
		testOut = await call(() => inv.testRoute(sel, payload, testType, testSubject), 'dry-run complete');
		testing = false;
	}

	function conditionChips(conds) {
		if (!Array.isArray(conds) || !conds.length) return ['matches every event'];
		return conds.map((c) => `${c.field || '?'} ${c.operator}${c.value !== undefined ? ' ' + (Array.isArray(c.value) ? c.value.join(', ') : c.value) : ''}`);
	}

	onMount(async () => {
		await load();
		const openId = $page.url.searchParams.get('open');
		if (openId) select(openId, true);
	});
</script>

<div class="page-head">
	<div>
		<h1>Routes</h1>
		<p class="lead">Connect a source to destinations with conditions and fan-out rules. Pick sources and destinations from your environment — no raw keys to remember.</p>
	</div>
	<div class="head-actions">
		<button class="primary" on:click={startCreate}><Icon name="plus" size={15} /> New route</button>
	</div>
</div>

{#if error}<p class="status-bad">{error}</p>{/if}
{#if msg}<p class="status-ok">{msg}</p>{/if}

<div class="layout">
	<div class="panel list-panel">
		<strong>Routes</strong>
		{#if loading}
			<p class="hint">Loading routes…</p>
		{:else if routes.length}
			<div class="route-list">
				{#each routes as r (r.id)}
					<button type="button" class="route-card" class:on={sel === r.id} on:click={() => select(r.id)}>
						<span class="route-top">
							<span class="route-name">{r.name}</span>
							<span class="lamp {r.status === 'enabled' ? 'green' : 'grey'}">{r.status}</span>
						</span>
						<span class="route-flow">
							<span class="rf-node"><Icon name={(r.source_type ?? 'webhook') === 'webhook' ? 'webhook' : 'globe'} size={13} /> {r.source_name || 'source'}</span>
							<span class="rf-arrow">→</span>
							<span class="rf-node route"><Icon name="route" size={13} /> {r.destination_mode}</span>
							<span class="rf-arrow">→</span>
							<span class="rf-node"><Icon name="destination" size={13} /> {r.destinations} destination{r.destinations === 1 ? '' : 's'}</span>
						</span>
						<span class="route-meta">priority {r.priority} · {r.match_mode}</span>
					</button>
				{/each}
			</div>
		{:else}
			<div class="empty">
				<strong>No routes yet</strong>
				A route binds one source to destinations and decides which events pass using readable conditions.
				<div style="margin-top: 12px"><button class="primary" on:click={startCreate}>Create the first route</button></div>
			</div>
		{/if}
	</div>

	<div class="detail-col">
		{#if editing}
			<div class="panel editor-panel">
				<div class="detail-head">
					<div class="detail-title">
						<Icon name="route" size={20} badge />
						<div>
							<strong>{showCreate ? 'New route' : 'Edit route'}</strong>
							<span class="muted">Source → conditions → destinations</span>
						</div>
					</div>
					<button class="ghost small" on:click={() => { editing = false; showCreate = false; }}>Close</button>
				</div>

				<div class="form-row">
					<div class="field">
						<label for="r-name">Route name</label>
						<input id="r-name" type="text" placeholder="payments to ledger" bind:value={name} />
					</div>
					<div class="field" style="flex: 0 1 140px">
						<label for="r-priority">Priority</label>
						<input id="r-priority" type="number" min="1" bind:value={priority} />
					</div>
				</div>

				<div class="field">
					<label for="r-source">Source</label>
					{#if sources.length}
						<SearchSelect id="r-source" bind:value={source} options={sourceOptions} placeholder="Pick a source in this environment…" searchPlaceholder="Search sources by name or key…" />
					{:else}
						<div class="inline-empty">No sources in this environment yet. <a href="/sources">Create a source</a> first.</div>
					{/if}
				</div>

				<div class="section">
					<h3>Match conditions</h3>
					<p class="hint" style="margin-top: 0">All conditions must match. Available fields: <code>event_type</code>, <code>subject</code>, <code>source</code>, and any payload path such as <code>data.status</code> or <code>order_id</code>.</p>
					<ConditionBuilder bind:conditions />
				</div>

				<div class="section">
					<h3>Destinations</h3>
					<div class="dest-picker">
						<div class="dest-available">
							<div class="search-box">
								<Icon name="search" size={14} />
								<input type="search" placeholder="Search destinations by name, type or host…" bind:value={destQuery} />
							</div>
							<div class="avail-list">
								{#each filteredDests as d (d.public_key)}
									<label class="avail-row" class:on={selectedDests.includes(d.public_key)}>
										<input type="checkbox" checked={selectedDests.includes(d.public_key)} on:change={() => toggleDest(d.public_key)} />
										<Icon name={d.destination_type} size={15} />
										<span class="avail-main">
											<span>{d.name}</span>
											<em>{CONNECTORS[d.destination_type]?.label ?? d.destination_type}{d.target_summary ? ' · ' + d.target_summary : ''}</em>
										</span>
									</label>
								{:else}
									<p class="hint">{destinations.length ? 'No destination matches your search.' : 'No destinations yet.'} <a href="/destinations">Add a destination</a>.</p>
								{/each}
							</div>
						</div>
						<div class="dest-selected">
							<div class="picked-head">Selected <span>{selectedDests.length}</span></div>
							{#if selectedDests.length}
								<ol class="picked-list">
									{#each selectedDests as pub, i (pub)}
										{@const d = destById[pub]}
										<li
											class="picked-row"
											draggable="true"
											on:dragstart={(e) => onDragStart(i, e)}
											on:dragover={(e) => e.preventDefault()}
											on:drop={(e) => onDrop(i, e)}
											title="Drag to reorder"
										>
											<span class="grip" aria-hidden="true">⋮⋮</span>
											<span class="picked-n">{i + 1}</span>
											{#if d}<Icon name={d.destination_type} size={14} />{/if}
											<span class="picked-name">{d?.name ?? pub}</span>
											{#if d}<em class="picked-type">{CONNECTORS[d.destination_type]?.label ?? d.destination_type}</em>{/if}
											<span class="picked-actions">
												<button type="button" class="mini" on:click={() => moveDest(i, -1)} disabled={i === 0} aria-label="Move up">↑</button>
												<button type="button" class="mini" on:click={() => moveDest(i, 1)} disabled={i === selectedDests.length - 1} aria-label="Move down">↓</button>
												<button type="button" class="mini danger" on:click={() => toggleDest(pub)} aria-label="Remove"><Icon name="close" size={11} /></button>
											</span>
										</li>
									{/each}
								</ol>
								<p class="hint">Drag rows to reorder — used as execution order in sequential mode (and shown in delivery logs).</p>
							{:else}
								<p class="hint">Pick at least one destination from the list.</p>
							{/if}
						</div>
					</div>
				</div>

				<div class="section">
					<h3>Fan-out mode</h3>
					<div class="mode-grid">
						{#each MODES as m}
							<button type="button" class="mode-card" class:on={mode === m.value} on:click={() => (mode = m.value)}>
								<strong>{m.label}</strong>
								<span>{m.hint}</span>
							</button>
						{/each}
					</div>
				</div>

				<div class="section">
					<h3>When several routes match this source</h3>
					<div class="mode-grid">
						{#each MATCH_MODES as m}
							<button type="button" class="mode-card" class:on={matchMode === m.value} on:click={() => (matchMode = m.value)}>
								<strong>{m.label}</strong>
								<span>{m.hint}</span>
							</button>
						{/each}
					</div>
				</div>

				<div class="toolbar" style="margin-top: 16px">
					{#if showCreate}
						<button class="primary" on:click={createRoute} disabled={!canSave}>Create route</button>
					{:else}
						<button class="primary" on:click={saveRoute} disabled={!canSave}>Save changes</button>
					{/if}
					<button class="ghost" on:click={() => { editing = false; showCreate = false; }}>Cancel</button>
				</div>
			</div>
		{:else if !detail}
			<div class="panel pick-panel">
				<div class="pick-art"><Icon name="route" size={30} badge /></div>
				<strong>Select a route or create one</strong>
				<p class="lead">Routes match events from one source by readable conditions and fan them out to destinations. Select a route on the left to inspect its live flow and run a dry-run test.</p>
			</div>
		{:else}
			<div class="detail-panel">
				<div class="panel">
					<div class="detail-head">
						<div class="detail-title">
							<Icon name="route" size={20} badge />
							<div>
								<strong>{detail.name}</strong>
								<span class="muted mono">{detail.public_key}</span>
							</div>
						</div>
						<div class="toolbar">
							<button class="primary" on:click={startEdit}>Edit route</button>
							<button on:click={toggle}>{detail.status === 'enabled' ? 'Disable' : 'Enable'}</button>
							<button class="danger small" on:click={remove}>Delete</button>
						</div>
					</div>

					<div class="flow-strip" aria-label="Route flow">
						<div class="flow-node src">
							<span class="fn-cap">Source</span>
							<Icon name={(detail.source?.source_type ?? 'webhook') === 'webhook' ? 'webhook' : 'globe'} size={16} badge />
							<strong>{detail.source?.name ?? detail.source_id}</strong>
							<em>{detail.source?.source_type ?? 'source'}</em>
						</div>
						<div class="flow-link">
							<svg viewBox="0 0 80 16" preserveAspectRatio="none"><line x1="0" y1="8" x2="70" y2="8" /><path d="M66 3l8 5-8 5" /></svg>
						</div>
						<div class="flow-node route-node">
							<span class="fn-cap">Route</span>
							<Icon name="route" size={16} badge />
							<strong>{detail.name}</strong>
							<div class="chip-row">
								{#each conditionChips(detail.conditions) as c}<span class="cond-chip">{c}</span>{/each}
							</div>
							<em>{detail.destination_mode} · {detail.match_mode} · priority {detail.priority}</em>
						</div>
						<div class="flow-link">
							<svg viewBox="0 0 80 16" preserveAspectRatio="none"><line x1="0" y1="8" x2="70" y2="8" /><path d="M66 3l8 5-8 5" /></svg>
						</div>
						<div class="flow-dests">
							<span class="fn-cap">Destinations ({detail.destination_refs?.length ?? 0})</span>
							{#each detail.destination_refs ?? [] as d}
								<div class="flow-node dest-node">
									<Icon name={d.destination_type} size={15} badge />
									<span class="fn-main">
										<strong>{d.name}</strong>
										<em>{CONNECTORS[d.destination_type]?.label ?? d.destination_type}{d.target_summary ? ' · ' + d.target_summary : ''}</em>
									</span>
									<span class="pill">{d.execution_order + 1}</span>
								</div>
							{:else}
								<span class="hint">No destinations attached.</span>
							{/each}
						</div>
					</div>
				</div>

				<div class="panel">
					<strong>Dry-run test</strong>
					<p class="hint" style="margin-top: 0">No event or delivery is created — this only evaluates your conditions and lists the destinations that would fire.</p>
					<div class="form-row">
						<div class="field">
							<label for="t-type">Event type</label>
							<input id="t-type" type="text" bind:value={testType} placeholder="payment.settlement" />
						</div>
						<div class="field">
							<label for="t-subject">Subject (optional)</label>
							<input id="t-subject" type="text" bind:value={testSubject} placeholder="invoice_1042" />
						</div>
					</div>
					<div class="field">
						<label for="t-payload">Sample payload (JSON)</label>
						<textarea id="t-payload" rows="6" bind:value={testPayload}></textarea>
					</div>
					<div class="toolbar">
						<button class="primary" on:click={testRun} disabled={testing}><Icon name="play" size={13} /> {testing ? 'Evaluating…' : 'Run dry-run'}</button>
					</div>
					{#if testOut}
						<div class="test-result" class:match={testOut.matched}>
							<div class="tr-head">
								<span class="lamp {testOut.matched ? 'green' : 'red'}">{testOut.matched ? 'matched' : 'not matched'}</span>
								<span class="hint" style="margin: 0">evaluated {testOut.evaluated_conditions} condition{testOut.evaluated_conditions === 1 ? '' : 's'}</span>
							</div>
							{#if testOut.matched}
								<div class="tr-dests">
									{#if testOut.matched_destination_ids?.length}
										{#each testOut.matched_destination_ids as pk}
											{@const d = destById[pk]}
											<span class="tr-dest"><Icon name={d?.destination_type ?? 'delivery'} size={14} /> {d?.name ?? pk}</span>
										{/each}
									{:else}
										<span class="hint">Matched, but no enabled destinations are attached.</span>
									{/if}
								</div>
							{/if}
						</div>
					{/if}
				</div>
			</div>
		{/if}
	</div>
</div>

<style>
	.layout {
		display: grid;
		grid-template-columns: minmax(0, 0.8fr) minmax(0, 1.3fr);
		gap: 18px;
		align-items: start;
	}
	.list-panel {
		margin: 0;
		position: sticky;
		top: 16px;
	}
	.route-list {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.route-card {
		display: flex;
		flex-direction: column;
		gap: 7px;
		width: 100%;
		text-align: left;
		text-transform: none;
		letter-spacing: 0;
		font-family: var(--font-body);
		font-weight: 400;
		padding: 12px;
		background: var(--field);
		border: 1px solid var(--line-strong);
		border-radius: var(--radius-lg);
		color: var(--ink);
		transition: transform 0.14s, border-color 0.14s, box-shadow 0.14s;
	}
	.route-card:hover {
		border-color: var(--ink);
		transform: translateY(-1px);
		background: var(--field);
	}
	.route-card.on {
		border-color: var(--red);
		box-shadow: inset 3px 0 0 var(--red-bright);
	}
	.route-top {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 8px;
	}
	.route-name {
		font-family: var(--font-display);
		font-size: 15px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.03em;
	}
	.route-flow {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 5px;
	}
	.rf-node {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		font-size: 11px;
		padding: 3px 6px;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--paper-2);
		color: var(--ink-dim);
	}
	.rf-node.route {
		border-color: var(--red);
		color: var(--red);
		background: var(--red-dim);
	}
	.rf-arrow {
		color: var(--muted);
		font-family: var(--font-mono);
		font-size: 11px;
	}
	.route-meta {
		font-family: var(--font-type);
		font-size: 10px;
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
		color: var(--muted);
	}
	.pick-panel {
		text-align: center;
		padding: 36px 28px;
	}
	.pick-art {
		margin-bottom: 12px;
	}
	.pick-panel .lead {
		margin: 6px auto 0;
		max-width: 52ch;
	}
	.detail-head {
		display: flex;
		justify-content: space-between;
		align-items: flex-start;
		gap: 12px;
		flex-wrap: wrap;
		padding-bottom: 12px;
		margin-bottom: 14px;
		border-bottom: 1.5px solid var(--ink);
	}
	.detail-title {
		display: flex;
		align-items: center;
		gap: 10px;
	}
	.detail-title strong {
		display: block;
		font-family: var(--font-display);
		font-size: 20px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.02em;
	}
	.detail-title .mono {
		font-size: 10.5px;
		color: var(--muted);
	}
	.form-row {
		display: flex;
		gap: 10px;
		flex-wrap: wrap;
	}
	.form-row .field {
		flex: 1 1 190px;
	}
	.section {
		margin-top: 18px;
		padding-top: 14px;
		border-top: 1px dashed var(--line-strong);
	}
	.section h3 {
		margin: 0 0 10px;
	}
	.hint {
		color: var(--muted);
		font-size: 12.5px;
		margin: 6px 0 0;
	}
	.inline-empty {
		padding: 9px 10px;
		border: 1px dashed var(--line-strong);
		border-radius: var(--radius);
		font-size: 12.5px;
		color: var(--muted);
		background: var(--paper-2);
	}
	.dest-picker {
		display: grid;
		grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
		gap: 12px;
		align-items: start;
	}
	.dest-available,
	.dest-selected {
		border: 1px solid var(--line-strong);
		border-radius: var(--radius-lg);
		background: var(--paper-2);
		padding: 10px;
		min-width: 0;
		overflow: hidden;
	}
	.search-box {
		display: flex;
		align-items: center;
		gap: 7px;
		padding: 6px 9px;
		border: 1px solid var(--line-strong);
		border-bottom-width: 2px;
		border-radius: var(--radius);
		background: var(--field);
		color: var(--muted);
		margin-bottom: 8px;
	}
	.search-box input {
		border: none;
		border-bottom: none;
		background: transparent;
		padding: 2px 0;
		font-family: var(--font-body);
		font-size: 12.5px;
		color: var(--ink);
		width: 100%;
	}
	.search-box input:focus {
		outline: none;
		box-shadow: none;
	}
	.avail-list {
		display: flex;
		flex-direction: column;
		gap: 4px;
		max-height: 240px;
		overflow-y: auto;
	}
	.avail-row {
		display: flex !important;
		flex-direction: row !important;
		align-items: center;
		gap: 8px;
		margin: 0 !important;
		padding: 7px 8px;
		border: 1px solid transparent;
		border-radius: var(--radius);
		background: var(--field);
		cursor: pointer;
		text-transform: none !important;
		letter-spacing: 0 !important;
		font-family: var(--font-body) !important;
		font-size: 12.5px !important;
		color: var(--ink) !important;
		font-weight: 500 !important;
	}
	.avail-row:hover {
		border-color: var(--line-strong);
	}
	.avail-row.on {
		border-color: var(--red);
		background: var(--red-dim);
	}
	.avail-row input {
		width: auto;
		accent-color: var(--red-bright);
	}
	.avail-main {
		display: flex;
		flex-direction: column;
		min-width: 0;
		gap: 1px;
	}
	.avail-main em {
		font-style: normal;
		font-family: var(--font-type);
		font-size: 10px;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		color: var(--muted);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.picked-head {
		font-family: var(--font-type);
		font-size: 10.5px;
		font-weight: 700;
		letter-spacing: 0.08em;
		text-transform: uppercase;
		color: var(--muted);
		margin-bottom: 7px;
	}
	.picked-head span {
		color: var(--red);
	}
	.picked-list {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 5px;
	}
	.picked-row {
		display: flex;
		align-items: center;
		gap: 6px;
		padding: 6px 7px;
		background: var(--field);
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		cursor: grab;
		animation: pf-rise 0.15s ease both;
		min-width: 0;
		max-width: 100%;
	}
	.picked-row:active {
		cursor: grabbing;
	}
	.grip {
		color: var(--muted);
		font-size: 12px;
		letter-spacing: -2px;
	}
	.picked-n {
		font-family: var(--font-mono);
		font-size: 10px;
		color: var(--muted);
		width: 12px;
	}
	.picked-name {
		font-family: var(--font-mono);
		font-size: 12px;
		font-weight: 700;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		min-width: 0;
		flex: 1 1 auto;
	}
	.picked-type {
		font-style: normal;
		font-family: var(--font-type);
		font-size: 9.5px;
		text-transform: uppercase;
		color: var(--muted);
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
		flex: 0 1 auto;
		min-width: 0;
		max-width: 70px;
	}
	.picked-actions {
		display: inline-flex;
		gap: 3px;
		flex-shrink: 0;
	}
	.mini {
		padding: 3px 5px;
		font-size: 10px;
		line-height: 1;
		border: 1px solid var(--line-strong);
		background: var(--paper-2);
		color: var(--ink-dim);
		border-radius: var(--radius);
	}
	.mini.danger {
		color: var(--red);
		border-color: var(--red);
	}
	.mini:disabled {
		opacity: 0.35;
	}
	.mode-grid {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
		gap: 8px;
	}
	.mode-card {
		text-align: left;
		text-transform: none;
		letter-spacing: 0;
		font-family: var(--font-body);
		font-weight: 400;
		display: flex;
		flex-direction: column;
		gap: 3px;
		padding: 10px;
		background: var(--field);
		border: 1.5px solid var(--line-strong);
		border-radius: var(--radius);
		color: var(--ink);
	}
	.mode-card strong {
		font-family: var(--font-display);
		font-size: 13px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.04em;
	}
	.mode-card span {
		font-size: 11.5px;
		line-height: 1.4;
		color: var(--muted);
	}
	.mode-card.on {
		border-color: var(--red);
		background: var(--red-dim);
	}
	.flow-strip {
		display: flex;
		align-items: stretch;
		gap: 4px;
		flex-wrap: nowrap;
		overflow-x: auto;
		padding-bottom: 4px;
	}
	.flow-node {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 4px;
		padding: 9px 10px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius-lg);
		background: var(--field);
		min-width: 128px;
		max-width: 180px;
	}
	.flow-node.route-node {
		border-color: var(--red);
		background: var(--red-dim);
		flex: 0 1 178px;
		min-width: 150px;
	}
	.flow-node strong {
		font-family: var(--font-mono);
		font-size: 12px;
	}
	.flow-node em {
		font-style: normal;
		font-family: var(--font-type);
		font-size: 9.5px;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		color: var(--muted);
	}
	.fn-cap {
		font-family: var(--font-type);
		font-size: 9.5px;
		font-weight: 700;
		letter-spacing: 0.1em;
		text-transform: uppercase;
		color: var(--muted);
	}
	.chip-row {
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
		background: var(--paper-1);
		color: var(--ink-dim);
	}
	.flow-link {
		display: flex;
		align-items: center;
		width: 34px;
		flex-shrink: 0;
		color: var(--red);
	}
	.flow-link svg {
		width: 100%;
		height: 16px;
		overflow: visible;
	}
	.flow-link line,
	.flow-link path {
		stroke: currentColor;
		stroke-width: 2;
		fill: none;
		stroke-linecap: round;
		stroke-linejoin: round;
	}
	.flow-link line {
		stroke-dasharray: 6 4;
		animation: dash 1.2s linear infinite;
	}
	@keyframes dash {
		to {
			stroke-dashoffset: -20;
		}
	}
	.flow-dests {
		display: flex;
		flex-direction: column;
		gap: 5px;
		flex: 1 1 190px;
		min-width: 180px;
	}
	.flow-dests .flow-node {
		flex-direction: row;
		align-items: center;
		max-width: none;
		min-width: 0;
		gap: 9px;
	}
	.fn-main {
		display: flex;
		flex-direction: column;
		gap: 1px;
		min-width: 0;
		flex: 1;
	}
	.test-result {
		margin-top: 12px;
		padding: 10px 12px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--paper-2);
	}
	.test-result.match {
		border-color: var(--green);
		background: var(--green-dim);
	}
	.tr-head {
		display: flex;
		align-items: center;
		gap: 10px;
	}
	.tr-dests {
		display: flex;
		flex-wrap: wrap;
		gap: 6px;
		margin-top: 9px;
	}
	.tr-dest {
		display: inline-flex;
		align-items: center;
		gap: 5px;
		padding: 4px 8px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--field);
		font-family: var(--font-mono);
		font-size: 11.5px;
	}
	@media (max-width: 980px) {
		.layout {
			grid-template-columns: 1fr;
		}
		.list-panel {
			position: static;
		}
	}
	@media (max-width: 1060px) {
		.dest-picker {
			grid-template-columns: 1fr;
		}
	}
	@media (max-width: 720px) {
		.flow-strip {
			flex-wrap: wrap;
			overflow-x: visible;
		}
		.flow-link {
			display: none;
		}
		.flow-node,
		.flow-node.route-node {
			max-width: none;
			width: 100%;
			flex-basis: 100%;
		}
	}
</style>
