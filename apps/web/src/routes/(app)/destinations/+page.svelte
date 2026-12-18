<script>
	import { onMount } from 'svelte';
	import { page } from '$app/stores';
	import { inv, tunnels } from '$lib/api.js';
	import { CONNECTORS, CONNECTOR_CATEGORIES, emptyTarget } from '$lib/connector-schemas.js';
	import Icon from '$lib/components/Icon.svelte';
	import CopyButton from '$lib/components/CopyButton.svelte';
	import ConnectorFields from '$lib/components/ConnectorFields.svelte';
	import TransformEditor from '$lib/components/TransformEditor.svelte';
	import SelectMenu from '$lib/components/SelectMenu.svelte';

	let rows = [];
	let error = '';
	let msg = '';
	let loading = true;
	let tunnelServices = [];

	// create state
	let showCreate = false;
	let pickerQuery = '';
	let pickerCategory = 'all';
	let createName = '';
	let createType = 'http';
	let createTarget = emptyTarget('http');
	let createAuth = { type: 'none' };
	let createTimeout = 10000;

	// detail state
	let sel = null;
	let detail = null;
	let editName = '';
	let editStatus = 'enabled';
	let editType = 'http';
	let editTimeout = 10000;
	let editTarget = {};
	let editAuth = { type: 'none' };
	let editHeaders = {};
	let editRetry = {};
	let editTransform = [];
	let attempt = null;
	let testing = false;

	$: typeList = (() => {
		const q = pickerQuery.trim().toLowerCase();
		return Object.entries(CONNECTORS)
			.map(([type, c]) => ({ type, ...c }))
			.filter((c) => pickerCategory === 'all' || c.category === pickerCategory)
			.filter((c) => !q || `${c.label} ${c.type} ${c.category}`.toLowerCase().includes(q));
	})();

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
		const body = await call(() => inv.listDestinations());
		loading = false;
		if (body) rows = body.data ?? [];
		try {
			const t = await tunnels.listAllServices();
			tunnelServices = t?.data ?? [];
		} catch {
			tunnelServices = [];
		}
	}

	function pickCreateType(type) {
		createType = type;
		createTarget = emptyTarget(type);
		createAuth = { type: 'none' };
	}

	async function create() {
		const out = await call(
			() =>
				inv.createDestination({
					name: createName,
					destination_type: createType,
					target_config: createTarget,
					auth_config: createType === 'http' ? createAuth : { type: 'none' },
					timeout_ms: Number(createTimeout) || 10000
				}),
			'destination created'
		);
		if (out) {
			createName = '';
			showCreate = false;
			await load();
			await select(out.id, true);
		}
	}

	function hydrate(d) {
		detail = d;
		editName = d.name;
		editStatus = d.status;
		editType = d.destination_type;
		editTimeout = d.timeout_ms;
		editTarget = { ...(d.target_config ?? {}) };
		editAuth = d.auth_config && Object.keys(d.auth_config).length ? { ...d.auth_config } : { type: 'none' };
		editHeaders = { ...(d.headers ?? {}) };
		editRetry = { ...(d.retry_policy ?? {}) };
		editTransform = Array.isArray(d.transform_config) ? d.transform_config : [];
	}

	async function select(id, silent = false) {
		attempt = null;
		const d = await call(() => inv.getDestination(id), silent ? '' : undefined);
		if (!d) return;
		sel = id;
		showCreate = false;
		hydrate(d);
	}

	async function save() {
		const headers = {};
		for (const [k, v] of Object.entries(editHeaders)) if (k.trim()) headers[k.trim()] = v;
		const retry = {};
		for (const k of ['max_attempts', 'base_delay_ms', 'max_delay_ms']) {
			if (editRetry[k] !== '' && editRetry[k] != null) retry[k] = Number(editRetry[k]);
		}
		const out = await call(
			() =>
				inv.patchDestination(sel, {
					name: editName,
					status: editStatus,
					timeout_ms: Number(editTimeout) || 10000,
					target_config: editTarget,
					auth_config: editAuth,
					headers,
					retry_policy: retry,
					transform_config: editTransform
				}),
			'saved'
		);
		if (out) {
			hydrate(out);
			await load();
		}
	}

	async function remove() {
		if (!confirm('Delete this destination? Routes or workflows using it may block deletion.')) return;
		const r = await call(() => inv.deleteDestination(sel), 'deleted');
		if (r !== null) {
			sel = null;
			detail = null;
			await load();
		}
	}
	async function test() {
		testing = true;
		attempt = null;
		const out = await call(() => inv.testDestination(sel));
		testing = false;
		if (out) attempt = out;
	}
	function addHeader() {
		let i = 1;
		let key = 'X-Custom-Header';
		while (editHeaders[key] !== undefined) key = `X-Custom-Header-${++i}`;
		editHeaders = { ...editHeaders, [key]: '' };
	}
	function updateHeaderKey(oldKey, newKey) {
		const next = {};
		for (const [k, v] of Object.entries(editHeaders)) {
			const val = k === oldKey && v === '••••••••' ? '' : v;
			next[k === oldKey ? newKey : k] = val;
		}
		editHeaders = next;
	}
	function updateHeaderVal(key, val) {
		editHeaders = { ...editHeaders, [key]: val };
	}
	function removeHeader(key) {
		const next = { ...editHeaders };
		delete next[key];
		editHeaders = next;
	}

	onMount(async () => {
		await load();
		const openId = $page.url.searchParams.get('open');
		if (openId) select(openId, true);
	});
</script>

<div class="page-head">
	<div>
		<h1>Destinations</h1>
		<p class="lead">Delivery targets with per-product configuration, retries, transforms, headers and real test sends.</p>
	</div>
	<div class="head-actions">
		<button class="primary" on:click={() => { showCreate = !showCreate; detail = null; sel = null; }}>
			<Icon name="plus" size={15} /> New destination
		</button>
	</div>
</div>

{#if error}<p class="status-bad">{error}</p>{/if}
{#if msg}<p class="status-ok">{msg}</p>{/if}

<div class="layout">
	<div class="panel list-panel">
		<strong>Delivery targets</strong>
		{#if loading}
			<p class="hint">Loading destinations…</p>
		{:else if rows.length}
			<div class="dest-list">
				{#each rows as d (d.id)}
					{@const meta = CONNECTORS[d.destination_type]}
					<button type="button" class="dest-card" class:on={sel === d.id} on:click={() => select(d.id)}>
						<Icon name={d.destination_type} size={18} badge />
						<span class="dest-main">
							<span class="dest-title">{d.name}</span>
							<span class="dest-type">{meta?.label ?? d.destination_type}</span>
							{#if d.target_summary}<span class="dest-host mono">{d.target_summary}</span>{/if}
						</span>
						<span class="lamp {d.status === 'enabled' ? 'green' : d.status === 'disabled' ? 'grey' : 'amber'}">{d.status}</span>
					</button>
				{/each}
			</div>
		{:else}
			<div class="empty">
				<strong>No destinations yet</strong>
				Pick a product and configure its fields — HTTP, Kafka, Slack, Postgres, S3, SQS, Pub/Sub and more.
				<div style="margin-top: 12px"><button class="primary" on:click={() => (showCreate = true)}>Add a destination</button></div>
			</div>
		{/if}
	</div>

	<div class="detail-col">
		{#if showCreate}
			<div class="panel create-panel">
				<div class="detail-head">
					<div class="detail-title">
						<Icon name={createType} size={20} badge />
						<div>
							<strong>New destination</strong>
							<span class="muted">Choose a product, then fill its fields</span>
						</div>
					</div>
					<button class="ghost small" on:click={() => (showCreate = false)}>Close</button>
				</div>

				<div class="field">
					<label for="dest-name">Name</label>
					<input id="dest-name" type="text" placeholder="payments-api" bind:value={createName} />
				</div>

				<div class="picker-head">
					<div class="search-box">
						<Icon name="search" size={14} />
						<input type="search" placeholder="Search products…" bind:value={pickerQuery} />
					</div>
					<div class="cats">
						<button class="cat" class:on={pickerCategory === 'all'} on:click={() => (pickerCategory = 'all')}>All</button>
						{#each CONNECTOR_CATEGORIES as c}
							<button class="cat" class:on={pickerCategory === c} on:click={() => (pickerCategory = c)}>{c}</button>
						{/each}
					</div>
				</div>
				<div class="product-grid">
					{#each typeList as c}
						<button type="button" class="product-card" class:on={createType === c.type} on:click={() => pickCreateType(c.type)}>
							<Icon name={c.type} size={18} badge />
							<span>
								<strong>{c.label}</strong>
								<em>{c.description}</em>
							</span>
						</button>
					{:else}
						<p class="hint">No product matches “{pickerQuery}”.</p>
					{/each}
				</div>

				<div class="section">
					<h3>{CONNECTORS[createType].label} settings</h3>
					<ConnectorFields type={createType} bind:target={createTarget} services={tunnelServices} />
				</div>

				<div class="form-row">
					{#if createType === 'http'}
						<div class="field">
							<label for="create-auth">Auth</label>
							<SelectMenu
								id="create-auth"
								value={createAuth.type}
								options={[{ value: 'none', label: 'None' }, { value: 'bearer', label: 'Bearer token' }]}
								onchange={(v) => (createAuth = { ...createAuth, type: v })}
							/>
						</div>
						{#if createAuth.type === 'bearer'}
							<div class="field">
								<label for="create-token">Bearer token</label>
								<input id="create-token" type="password" placeholder="token" bind:value={createAuth.token} />
							</div>
						{/if}
					{/if}
					<div class="field" style="flex: 0 1 160px">
						<label for="create-timeout">Timeout (ms)</label>
						<input id="create-timeout" type="number" min="1" bind:value={createTimeout} />
					</div>
				</div>

				<div class="toolbar" style="margin-top: 12px">
					<button class="primary" on:click={create} disabled={!createName}>Create destination</button>
					<button class="ghost" on:click={() => (showCreate = false)}>Cancel</button>
				</div>
			</div>
		{:else if !detail}
			<div class="panel pick-panel">
				<div class="pick-art"><Icon name="destination" size={30} badge /></div>
				<strong>Select a destination or add one</strong>
				<p class="lead">Each connector has its own interactive form — no raw JSON. You can send a real test delivery, shape the payload, and tune retries per target.</p>
				<div class="mini-products">
					{#each ['http', 'slack', 'kafka', 'postgres', 's3', 'email', 'tunnel'] as t}
						<span class="mini-prod"><Icon name={t} size={14} badge /> {CONNECTORS[t].label}</span>
					{/each}
				</div>
			</div>
		{:else}
			<div class="panel detail-panel">
				<div class="detail-head">
					<div class="detail-title">
						<Icon name={editType} size={20} badge />
						<div>
							<strong>{detail.name}</strong>
							<span class="muted">{CONNECTORS[editType]?.label ?? editType} · <span class="mono">{detail.id}</span></span>
						</div>
					</div>
					<div class="toolbar">
						<button class="primary" on:click={save}>Save changes</button>
						<button on:click={test} disabled={testing}><Icon name="play" size={13} /> {testing ? 'Sending…' : 'Send test'}</button>
						<button class="danger small" on:click={remove}>Delete</button>
					</div>
				</div>

				{#if attempt}
					<div class="test-result {attempt.error_message ? 'bad' : 'ok'}">
						<Icon name={attempt.error_message ? 'close' : 'check'} size={15} />
						<span>
							Attempt #{attempt.attempt_number} · HTTP {attempt.response_status ?? '—'} · {attempt.latency_ms} ms
							{#if attempt.error_code}<em>({attempt.error_code})</em>{/if}
							{#if attempt.error_message}<span class="err">{attempt.error_message}</span>{/if}
						</span>
					</div>
				{/if}

				<div class="form-row">
					<div class="field">
						<label for="det-name">Name</label>
						<input id="det-name" type="text" bind:value={editName} />
					</div>
					<div class="field" style="flex: 0 1 160px">
						<label for="det-status">Status</label>
						<SelectMenu
							id="det-status"
							value={editStatus}
							options={['enabled', 'disabled', 'degraded', 'unreachable', 'unknown']}
							onchange={(v) => (editStatus = v)}
						/>
					</div>
					<div class="field" style="flex: 0 1 150px">
						<label for="det-timeout">Timeout (ms)</label>
						<input id="det-timeout" type="number" min="1" bind:value={editTimeout} />
					</div>
				</div>
				<p class="hint">Public key: <code class="code-chip">{detail.public_key}</code> <CopyButton text={detail.public_key} label="Copy key" small /></p>
				<p class="hint">Saved credentials are encrypted at rest and shown as ••••••••. Leave a masked field unchanged to keep the stored secret.</p>

				<div class="section">
					<h3>{CONNECTORS[editType]?.label ?? editType} connection</h3>
					<ConnectorFields type={editType} bind:target={editTarget} services={tunnelServices} />
				</div>

				{#if editType === 'http'}
					<div class="section">
						<h3>Authentication</h3>
						<div class="form-row">
							<div class="field" style="flex: 0 1 200px">
								<label for="edit-auth">HTTP auth</label>
								<SelectMenu
									id="edit-auth"
									value={editAuth.type}
									options={[{ value: 'none', label: 'None' }, { value: 'bearer', label: 'Bearer token' }]}
									onchange={(v) => (editAuth = { ...editAuth, type: v })}
								/>
							</div>
							{#if editAuth.type === 'bearer'}
								<div class="field">
									<label for="edit-token">Bearer token</label>
									<input id="edit-token" type="password" bind:value={editAuth.token} />
								</div>
							{/if}
						</div>
					</div>
				{/if}

				<div class="section">
					<h3>Headers</h3>
					{#if Object.entries(editHeaders).length}
						<div class="kv-editor">
							{#each Object.entries(editHeaders) as [hk, hv]}
								<div class="kv-row">
									<input type="text" placeholder="Header name" value={hk} on:change={(e) => updateHeaderKey(hk, e.currentTarget.value)} />
									<input type="text" placeholder="Value (supports {{event_type}})" value={hv} on:input={(e) => updateHeaderVal(hk, e.currentTarget.value)} />
									<button type="button" class="ghost small" on:click={() => removeHeader(hk)} aria-label="Remove header"><Icon name="close" size={13} /></button>
								</div>
							{/each}
						</div>
					{:else}
						<p class="hint">No custom headers. They are sent with every delivery (template variables allowed).</p>
					{/if}
					<button type="button" class="add-dash" on:click={addHeader}><Icon name="plus" size={12} /> Add header</button>
				</div>

				<div class="section">
					<h3>Retries</h3>
					<p class="hint" style="margin-top: 0">Defaults: 10 attempts, exponential backoff from 5s up to 1h. Leave blank to use defaults.</p>
					<div class="form-row">
						<div class="field">
							<label for="retry-max">Max attempts</label>
							<input id="retry-max" type="number" min="1" placeholder="10" bind:value={editRetry.max_attempts} />
						</div>
						<div class="field">
							<label for="retry-base">Base delay (ms)</label>
							<input id="retry-base" type="number" min="1" placeholder="5000" bind:value={editRetry.base_delay_ms} />
						</div>
						<div class="field">
							<label for="retry-maxd">Max delay (ms)</label>
							<input id="retry-maxd" type="number" min="1" placeholder="3600000" bind:value={editRetry.max_delay_ms} />
						</div>
					</div>
				</div>

				<div class="section">
					<h3>Payload transformation</h3>
					<TransformEditor bind:ops={editTransform} />
				</div>
			</div>
		{/if}
	</div>
</div>

<style>
	.layout {
		display: grid;
		grid-template-columns: minmax(0, 0.85fr) minmax(0, 1.25fr);
		gap: 18px;
		align-items: start;
	}
	.list-panel {
		margin: 0;
		position: sticky;
		top: 16px;
	}
	.dest-list {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.dest-card {
		display: flex;
		align-items: center;
		gap: 11px;
		width: 100%;
		text-align: left;
		text-transform: none;
		letter-spacing: 0;
		font-family: var(--font-body);
		font-weight: 400;
		padding: 11px;
		background: var(--field);
		border: 1px solid var(--line-strong);
		border-radius: var(--radius-lg);
		color: var(--ink);
		transition: transform 0.14s, border-color 0.14s, box-shadow 0.14s;
	}
	.dest-card:hover {
		border-color: var(--ink);
		transform: translateY(-1px);
		background: var(--field);
	}
	.dest-card.on {
		border-color: var(--red);
		box-shadow: inset 3px 0 0 var(--red-bright);
	}
	.dest-main {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 1px;
	}
	.dest-title {
		font-family: var(--font-display);
		font-size: 15px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.03em;
	}
	.dest-type {
		font-family: var(--font-type);
		font-size: 10.5px;
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
		color: var(--muted);
	}
	.dest-host {
		font-size: 11px;
		color: var(--ink-dim);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.pick-panel {
		text-align: center;
		padding: 36px 28px;
	}
	.pick-art {
		margin-bottom: 12px;
	}
	.pick-panel .lead {
		margin: 6px auto 16px;
		max-width: 54ch;
	}
	.mini-products {
		display: flex;
		flex-wrap: wrap;
		justify-content: center;
		gap: 8px;
	}
	.mini-prod {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		padding: 6px 9px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--field);
		font-family: var(--font-type);
		font-size: 10.5px;
		font-weight: 700;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		color: var(--ink-dim);
	}
	.detail-head {
		display: flex;
		justify-content: space-between;
		align-items: flex-start;
		gap: 12px;
		flex-wrap: wrap;
		padding-bottom: 12px;
		margin-bottom: 12px;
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
	.detail-title .muted {
		font-size: 11.5px;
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
	.picker-head {
		display: flex;
		flex-direction: column;
		gap: 8px;
		margin: 12px 0;
	}
	.search-box {
		display: flex;
		align-items: center;
		gap: 7px;
		padding: 7px 10px;
		border: 1px solid var(--line-strong);
		border-bottom-width: 2px;
		border-radius: var(--radius);
		background: var(--field);
		color: var(--muted);
	}
	.search-box input {
		border: none;
		border-bottom: none;
		background: transparent;
		padding: 2px 0;
		font-family: var(--font-body);
		font-size: 13px;
		width: 100%;
		color: var(--ink);
	}
	.search-box input:focus {
		outline: none;
		box-shadow: none;
	}
	.cats {
		display: flex;
		flex-wrap: wrap;
		gap: 5px;
	}
	.cat {
		font-family: var(--font-type);
		font-size: 10px;
		font-weight: 700;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		padding: 5px 8px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--paper-2);
		color: var(--ink-dim);
	}
	.cat.on {
		background: var(--ink);
		color: var(--paper-1);
		border-color: var(--ink);
	}
	.product-grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
		gap: 8px;
	}
	.product-card {
		display: flex;
		align-items: flex-start;
		gap: 9px;
		text-align: left;
		text-transform: none;
		letter-spacing: 0;
		font-family: var(--font-body);
		font-weight: 400;
		padding: 9px 10px;
		background: var(--field);
		border: 1.5px solid var(--line-strong);
		border-radius: var(--radius);
		color: var(--ink);
	}
	.product-card:hover {
		border-color: var(--ink);
		background: var(--field);
	}
	.product-card.on {
		border-color: var(--red);
		background: var(--red-dim);
	}
	.product-card span {
		display: flex;
		flex-direction: column;
		gap: 2px;
		min-width: 0;
	}
	.product-card strong {
		font-family: var(--font-display);
		font-size: 13px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.03em;
	}
	.product-card em {
		font-style: normal;
		font-size: 11px;
		line-height: 1.35;
		color: var(--muted);
	}
	.kv-editor {
		display: flex;
		flex-direction: column;
		gap: 6px;
	}
	.kv-row {
		display: grid;
		grid-template-columns: minmax(120px, 0.8fr) minmax(160px, 1.2fr) 34px;
		gap: 6px;
	}
	.kv-row input {
		font-size: 12px;
		padding: 7px 8px;
	}
	.add-dash {
		margin-top: 8px;
		display: inline-flex;
		align-items: center;
		gap: 5px;
		padding: 6px 10px;
		font-size: 10.5px;
		background: transparent;
		border: 1px dashed var(--line-strong);
		color: var(--ink-dim);
	}
	.add-dash:hover {
		background: var(--paper-2);
		border-color: var(--ink);
	}
	.test-result {
		display: flex;
		align-items: flex-start;
		gap: 8px;
		padding: 9px 11px;
		border-radius: var(--radius);
		border: 1px solid var(--green);
		background: var(--green-dim);
		color: var(--green);
		font-size: 12.5px;
		margin-bottom: 10px;
	}
	.test-result.bad {
		border-color: var(--red);
		background: var(--red-dim);
		color: var(--red);
	}
	.test-result em {
		font-style: normal;
		font-family: var(--font-type);
		font-size: 10px;
		text-transform: uppercase;
	}
	.test-result .err {
		display: block;
		color: var(--ink-dim);
		font-family: var(--font-mono);
		font-size: 11.5px;
		margin-top: 3px;
		word-break: break-word;
	}
	.hint {
		color: var(--muted);
		font-size: 12.5px;
		margin: 6px 0 8px;
	}
	@media (max-width: 980px) {
		.layout {
			grid-template-columns: 1fr;
		}
		.list-panel {
			position: static;
		}
	}
</style>
