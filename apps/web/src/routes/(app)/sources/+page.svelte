<script>
	import { onMount } from 'svelte';
	import { page } from '$app/stores';
	import { inv, API_BASE } from '$lib/api.js';
	import { SOURCE_TYPES } from '$lib/icons.js';
	import Icon from '$lib/components/Icon.svelte';
	import CopyButton from '$lib/components/CopyButton.svelte';
	import SelectMenu from '$lib/components/SelectMenu.svelte';

	const METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS'];
	const PRESETS = {
		open: { label: 'Open webhook', hint: 'No auth, no signature — accepts any method.', auth: { type: 'none' }, sig: { type: 'none' } },
		midtrans: { label: 'Midtrans notification', hint: 'POST JSON, SHA512 signature_key checked with your Server Key (no header auth).', auth: { type: 'none' }, sig: { type: 'midtrans', server_key: '' } },
		hmac: { label: 'HMAC signed', hint: 'Secret header + X-Signature HMAC SHA-256 of the raw body.', auth: { type: 'secret', header: 'X-Webhook-Secret', secret: '' }, sig: { type: 'hmac', algorithm: 'sha256', header: 'X-Signature', prefix: 'sha256=', secret: '' } }
	};

	let rows = [];
	let error = '';
	let msg = '';
	let loading = true;
	let showCreate = false;
	let createName = '';
	let createType = 'webhook';
	let createPreset = 'midtrans';

	let sel = null;
	let detail = null;
	let editName = '';
	let editStatus = 'enabled';
	let methods = [];
	let authType = 'none';
	let auth = {};
	let sigType = 'none';
	let sig = {};
	let secret = '';
	let sampleMethod = 'POST';

	$: ingestUrl = detail ? `${API_BASE}/v1/sources/${detail.endpoint_key}/events` : '';
	$: sampleCurl = (() => {
		if (!detail) return '';
		if (sampleMethod === 'GET') {
			return `curl -X GET '${ingestUrl}?event_type=payment.settlement&order_id=ORDER-123'`;
		}
		const lines = [
			`curl -X ${sampleMethod} '${ingestUrl}'`,
			`  -H 'Content-Type: application/json'`,
			`  -H 'X-PayloadFox-Event-Type: payment.settlement'`,
			`  -H 'Idempotency-Key: pay-1'`
		];
		if (sampleMethod !== 'HEAD') lines.push(`  -d '{"order_id":"ORDER-123","status":"paid"}'`);
		return lines.join(' \\\n');
	})();

	function flash(text) {
		msg = text;
		setTimeout(() => {
			if (msg === text) msg = '';
		}, 2600);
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
		const body = await call(() => inv.listSources());
		loading = false;
		if (body) rows = body.data ?? [];
	}

	function hydrateAuth() {
		const cfg = detail?.auth_config ?? {};
		let type = cfg.type ?? 'none';
		if (!cfg.type && cfg.secret) type = 'secret';
		authType = type;
		auth = { ...cfg };
		if (authType === 'secret') auth.header = auth.header || 'X-Webhook-Secret';
		if (authType === 'basic') auth.username = auth.username || '';
		if (authType === 'bearer') auth.token = auth.token || auth.secret || '';
	}
	function hydrateSig() {
		const cfg = detail?.signature_config ?? {};
		sigType = cfg.type ?? 'none';
		sig = { ...cfg };
		if (sigType === 'hmac') {
			sig.algorithm = sig.algorithm || 'sha256';
			sig.header = sig.header || 'X-Signature';
			sig.prefix = sig.prefix ?? 'sha256=';
			sig.secret = sig.secret || '';
		}
		if (sigType === 'midtrans') sig.server_key = sig.server_key || '';
	}

	async function select(id, silent = false) {
		secret = '';
		const d = await call(() => inv.getSource(id), silent ? '' : undefined);
		if (!d) return;
		detail = d;
		sel = id;
		editName = d.name;
		editStatus = d.status;
		methods = [...(d.allowed_methods ?? [])];
		hydrateAuth();
		hydrateSig();
	}

	async function create() {
		const preset = PRESETS[createPreset];
		const authPayload = createPreset === 'hmac'
			? { ...preset.auth, secret: 'whsec_' + crypto.randomUUID().replaceAll('-', '').slice(0, 24) }
			: preset.auth;
		const out = await call(
			() =>
				inv.createSource({
					name: createName,
					source_type: createType,
					auth_config: authPayload,
					signature_config: preset.sig,
					allowed_methods: []
				}),
			'source created'
		);
		if (out) {
			if (createPreset === 'hmac') secret = authPayload.secret;
			createName = '';
			showCreate = false;
			await load();
			await select(out.id, true);
		}
	}

	function toggleMethod(m) {
		methods = methods.includes(m) ? methods.filter((x) => x !== m) : [...methods, m];
	}

	async function save() {
		const authCfg = { type: authType };
		if (authType === 'secret') {
			authCfg.header = auth.header || 'X-Webhook-Secret';
			authCfg.secret = auth.secret || '';
			if (authCfg.header === 'X-Webhook-Secret') delete authCfg.header;
		} else if (authType === 'bearer') {
			authCfg.token = auth.token || '';
		} else if (authType === 'basic') {
			authCfg.username = auth.username || '';
			authCfg.password = auth.password || '';
		}
		const sigCfg = { type: sigType };
		if (sigType === 'hmac') {
			sigCfg.algorithm = sig.algorithm || 'sha256';
			sigCfg.header = sig.header || 'X-Signature';
			sigCfg.prefix = sig.prefix ?? '';
			sigCfg.secret = sig.secret || '';
		} else if (sigType === 'midtrans') {
			sigCfg.server_key = sig.server_key || '';
		}
		const out = await call(
			() =>
				inv.patchSource(sel, {
					name: editName,
					status: editStatus,
					allowed_methods: methods,
					auth_config: authCfg,
					signature_config: sigCfg
				}),
			'source saved'
		);
		if (out) {
			detail = out;
			hydrateAuth();
			hydrateSig();
			await load();
		}
	}

	async function rotate() {
		const out = await call(() => inv.rotateSource(sel), 'secret generated — copy it now');
		if (out) {
			secret = out.secret;
			authType = 'secret';
			auth = { ...auth, secret: out.secret, header: auth.header || 'X-Webhook-Secret' };
		}
	}

	async function remove() {
		if (!confirm('Delete this source? Routes using it must be removed first.')) return;
		const r = await call(() => inv.deleteSource(sel), 'deleted');
		if (r !== null) {
			sel = null;
			detail = null;
			await load();
		}
	}

	onMount(async () => {
		await load();
		const openId = $page.url.searchParams.get('open');
		if (openId) select(openId, true);
	});
</script>

<div class="page-head">
	<div>
		<h1>Sources</h1>
		<p class="lead">Ingress endpoints for this environment. Configure the HTTP methods, caller auth, and provider signature check per source.</p>
	</div>
	<div class="head-actions">
		<button class="primary" on:click={() => (showCreate = !showCreate)}>
			<Icon name="plus" size={15} /> New source
		</button>
	</div>
</div>

{#if error}<p class="status-bad">{error}</p>{/if}
{#if msg}<p class="status-ok">{msg}</p>{/if}

{#if showCreate}
	<div class="panel create-panel">
		<strong>New source</strong>
		<div class="create-grid">
			<div class="field">
				<label for="src-name">Name</label>
				<input id="src-name" type="text" placeholder="midtrans-payments" bind:value={createName} />
			</div>
			<div class="field">
				<label>Source type</label>
				<div class="type-grid">
					{#each SOURCE_TYPES.slice(0, 5) as t}
						<button type="button" class="type-card" class:on={createType === t.value} on:click={() => (createType = t.value)}>
							<Icon name={t.value === 'webhook' ? 'webhook' : t.value === 'sdk' ? 'workflow' : 'globe'} size={16} />
							<span><strong>{t.label}</strong><em>{t.hint}</em></span>
						</button>
					{/each}
				</div>
			</div>
			<div class="field">
				<label>Start from preset</label>
				<div class="preset-row">
					{#each Object.entries(PRESETS) as [key, p]}
						<button type="button" class="preset" class:on={createPreset === key} on:click={() => (createPreset = key)}>
							{createPreset === key ? '● ' : '○ '}{p.label}
						</button>
					{/each}
				</div>
				<p class="hint">{PRESETS[createPreset].hint}</p>
			</div>
		</div>
		<div class="toolbar" style="margin-top: 12px">
			<button class="primary" on:click={create} disabled={!createName}>Create source</button>
			<button class="ghost" on:click={() => (showCreate = false)}>Cancel</button>
		</div>
	</div>
{/if}

<div class="layout">
	<div class="panel list-panel">
		<strong>Ingress endpoints</strong>
		{#if loading}
			<p class="hint">Loading sources…</p>
		{:else if rows.length}
			<div class="source-list">
				{#each rows as s (s.ID ?? s.id)}
					{@const id = s.ID ?? s.id}
					{@const stype = s.Type ?? s.source_type}
					<button type="button" class="source-card" class:on={sel === id} on:click={() => select(id)}>
						<Icon name={stype === 'webhook' ? 'webhook' : 'globe'} size={18} badge />
						<span class="source-main">
							<span class="source-title">{s.Name ?? s.name}</span>
							<span class="source-sub">
								<span class="pill">{stype}</span>
								<span class="pill {((s.Status ?? s.status) === 'enabled') ? 'green' : ''}">{s.Status ?? s.status}</span>
								<span class="pill">{(s.auth_type ?? s.AuthType) && (s.auth_type ?? s.AuthType) !== 'none' ? 'auth: ' + (s.auth_type ?? s.AuthType) : 'open'}</span>
								{#if (s.signature_type ?? s.SignatureType) && (s.signature_type ?? s.SignatureType) !== 'none'}<span class="pill blue">sig: {s.signature_type ?? s.SignatureType}</span>{/if}
							</span>
							<span class="source-meta">
								<code class="code-chip">{s.EndpointKey ?? s.endpoint_key}</code>
								{#if (s.Allowed ?? s.allowed_methods ?? []).length}
									<span class="methods">{(s.allowed_methods ?? s.Allowed).join(' · ')}</span>
								{:else}
									<span class="methods">ANY METHOD</span>
								{/if}
							</span>
						</span>
						<Icon name="chevron" size={14} />
					</button>
				{/each}
			</div>
		{:else}
			<div class="empty">
				<strong>No sources yet</strong>
				Create a source to get an ingest URL. Providers like Midtrans only need the URL; PayloadFox verifies their signature if you configure it.
				<div style="margin-top: 12px"><button class="primary" on:click={() => (showCreate = true)}>Create the first source</button></div>
			</div>
		{/if}
	</div>

	<div class="detail-col">
		{#if !detail}
			<div class="panel pick-panel">
				<div class="pick-art"><Icon name="webhook" size={30} badge /></div>
				<strong>Select a source to configure it</strong>
				<p class="lead">Every source has its own ingest URL, method rules, auth check, and provider signature verification. Pick one on the left or create a new source.</p>
				<ul class="tip-list">
					<li><strong>Midtrans</strong> sends POST JSON with a <code>signature_key</code>; choose the Midtrans preset and paste your Server Key.</li>
					<li><strong>Open hooks</strong> need no auth — leave methods empty to accept any HTTP method.</li>
					<li><strong>HMAC hooks</strong> can require a shared header secret and an HMAC signature over the raw body.</li>
				</ul>
			</div>
		{:else}
			<div class="panel">
				<div class="detail-head">
					<div class="detail-title">
						<Icon name={detail.source_type === 'webhook' ? 'webhook' : 'globe'} size={20} badge />
						<div>
							<strong>{detail.name}</strong>
							<span class="muted mono">{detail.id}</span>
						</div>
					</div>
					<div class="toolbar">
						<button class="primary" on:click={save}>Save changes</button>
						<button class="danger small" on:click={remove}>Delete</button>
					</div>
				</div>

				<div class="form-row">
					<div class="field">
						<label for="det-name">Name</label>
						<input id="det-name" type="text" bind:value={editName} />
					</div>
					<div class="field" style="flex: 0 1 170px">
						<label for="det-status">Status</label>
						<SelectMenu id="det-status" value={editStatus} options={['enabled', 'disabled']} onchange={(v) => (editStatus = v)} />
					</div>
				</div>

				<div class="section">
					<h3>Ingest endpoint</h3>
					<div class="endpoint-line">
						<code class="endpoint">{ingestUrl}</code>
						<CopyButton text={ingestUrl} label="Copy URL" small />
					</div>
					<p class="hint">Send the provider's callback to this URL. PayloadFox accepts <strong>any HTTP method</strong> by default; restrict below when a source should only answer specific verbs. Saved auth/signature secrets are encrypted at rest and masked — leave a masked field unchanged to keep it.</p>
				</div>

				<div class="section">
					<h3>Allowed methods</h3>
					<div class="method-picker">
						{#each METHODS as m}
							<label class="check-chip" class:on={methods.includes(m)}>
								<input type="checkbox" checked={methods.includes(m)} on:change={() => toggleMethod(m)} />
								<span>{m}</span>
							</label>
						{/each}
					</div>
					<p class="hint">{methods.length ? `Only ${methods.join(', ')} reach the ingest handler; other verbs answer 405.` : 'No restriction — every HTTP method is accepted (GET uses query parameters as the event payload).'}</p>
				</div>

				<div class="section">
					<h3>Caller authentication</h3>
					<div class="field">
						<label for="auth-type">How callers prove they are allowed</label>
						<SelectMenu
							id="auth-type"
							value={authType}
							options={[
								{ value: 'none', label: 'No auth — open endpoint', sublabel: 'Midtrans verifies its body signature instead' },
								{ value: 'secret', label: 'Shared secret in a header' },
								{ value: 'bearer', label: 'Bearer token (Authorization: Bearer …)' },
								{ value: 'basic', label: 'HTTP Basic (username + password)' }
							]}
							onchange={(v) => (authType = v)}
						/>
					</div>
					{#if authType === 'secret'}
						<div class="form-row">
							<div class="field">
								<label for="auth-header">Header name</label>
								<input id="auth-header" type="text" placeholder="X-Webhook-Secret" bind:value={auth.header} />
							</div>
							<div class="field">
								<label for="auth-secret">Secret value</label>
								<div class="secret-line">
									<input id="auth-secret" type="text" placeholder="paste or generate" bind:value={auth.secret} />
									<button type="button" class="ghost" on:click={rotate}>Generate</button>
								</div>
							</div>
						</div>
					{:else if authType === 'bearer'}
						<div class="field">
							<label for="auth-token">Bearer token</label>
							<input id="auth-token" type="text" placeholder="paste token" bind:value={auth.token} />
						</div>
					{:else if authType === 'basic'}
						<div class="form-row">
							<div class="field">
								<label for="auth-user">Username</label>
								<input id="auth-user" type="text" bind:value={auth.username} />
							</div>
							<div class="field">
								<label for="auth-pass">Password</label>
								<input id="auth-pass" type="password" bind:value={auth.password} />
							</div>
						</div>
					{:else}
						<p class="hint">No header check. Choose a provider signature below if the sender signs its payload.</p>
					{/if}
					{#if secret}
						<div class="secret-banner">
							<span>New secret — copy it now (shown once):</span>
							<code>{secret}</code>
							<CopyButton text={secret} label="Copy secret" small />
						</div>
					{/if}
				</div>

				<div class="section">
					<h3>Provider signature verification</h3>
					<div class="field">
						<label for="sig-type">Verification mode</label>
						<SelectMenu
							id="sig-type"
							value={sigType}
							options={[
								{ value: 'none', label: 'None — accept payload as-is' },
								{ value: 'hmac', label: 'HMAC signature header (SHA-256 / SHA-512)' },
								{ value: 'midtrans', label: 'Midtrans — SHA512 signature_key in body' }
							]}
							onchange={(v) => (sigType = v)}
						/>
					</div>
					{#if sigType === 'hmac'}
						<div class="form-row">
							<div class="field">
								<label for="sig-algo">Algorithm</label>
								<SelectMenu
									id="sig-algo"
									value={sig.algorithm ?? 'sha256'}
									options={[{ value: 'sha256', label: 'HMAC-SHA256' }, { value: 'sha512', label: 'HMAC-SHA512' }]}
									onchange={(v) => (sig = { ...sig, algorithm: v })}
								/>
							</div>
							<div class="field">
								<label for="sig-header">Signature header</label>
								<input id="sig-header" type="text" placeholder="X-Signature" bind:value={sig.header} />
							</div>
						</div>
						<div class="form-row">
							<div class="field">
								<label for="sig-prefix">Value prefix (optional)</label>
								<input id="sig-prefix" type="text" placeholder="sha256=" bind:value={sig.prefix} />
							</div>
							<div class="field">
								<label for="sig-secret">Signing secret</label>
								<input id="sig-secret" type="text" bind:value={sig.secret} />
							</div>
						</div>
						<p class="hint">Computed over the raw request body before JSON parsing.</p>
					{:else if sigType === 'midtrans'}
						<div class="field">
							<label for="sig-server-key">Midtrans Server Key</label>
							<input id="sig-server-key" type="text" placeholder="SB-Mid-server-…" bind:value={sig.server_key} />
						</div>
						<p class="hint">Verifies <code>signature_key = SHA512(order_id + status_code + gross_amount + server_key)</code> exactly like Midtrans notifications. No caller auth header needed.</p>
					{/if}
				</div>

				<div class="section">
					<h3>Try it</h3>
					<div class="sample-controls">
						<label class="sr-only" for="sample-method">Sample method</label>
						<SelectMenu id="sample-method" compact value={sampleMethod} options={METHODS} onchange={(v) => (sampleMethod = v)} />
						<span class="hint">Live URL with your endpoint key. Header auth / signatures must match the settings above.</span>
					</div>
					<pre class="sample">{sampleCurl}</pre>
					<div class="toolbar"><CopyButton text={sampleCurl} label="Copy curl" small /></div>
				</div>
			</div>
		{/if}
	</div>
</div>

<style>
	.create-panel {
		animation: pf-rise 0.18s ease both;
	}
	.create-grid {
		display: flex;
		flex-direction: column;
		gap: 12px;
	}
	.type-grid {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
		gap: 8px;
	}
	.type-card {
		display: flex;
		align-items: flex-start;
		gap: 8px;
		text-align: left;
		text-transform: none;
		letter-spacing: 0;
		font-family: var(--font-body);
		font-weight: 500;
		font-size: 12.5px;
		padding: 9px 10px;
		background: var(--field);
		border: 1.5px solid var(--line-strong);
		border-radius: var(--radius);
		color: var(--ink);
	}
	.type-card span {
		display: flex;
		flex-direction: column;
		gap: 2px;
	}
	.type-card strong {
		font-family: var(--font-display);
		font-size: 13px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.04em;
	}
	.type-card em {
		font-style: normal;
		font-size: 11px;
		color: var(--muted);
		line-height: 1.35;
	}
	.type-card.on {
		border-color: var(--red);
		background: var(--red-dim);
	}
	.preset-row {
		display: flex;
		gap: 6px;
		flex-wrap: wrap;
	}
	.preset {
		font-family: var(--font-type);
		font-size: 11px;
		font-weight: 700;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		padding: 7px 10px;
		background: var(--paper-2);
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		color: var(--ink-dim);
	}
	.preset.on {
		border-color: var(--red);
		background: var(--red-dim);
		color: var(--red);
	}
	.layout {
		display: grid;
		grid-template-columns: minmax(0, 0.95fr) minmax(0, 1.15fr);
		gap: 18px;
		align-items: start;
	}
	.list-panel {
		margin: 0;
		position: sticky;
		top: 16px;
	}
	.source-list {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.source-card {
		display: flex;
		align-items: center;
		gap: 12px;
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
	.source-card:hover {
		border-color: var(--ink);
		transform: translateY(-1px);
		background: var(--field);
	}
	.source-card.on {
		border-color: var(--red);
		box-shadow: inset 3px 0 0 var(--red-bright);
	}
	.source-main {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 4px;
	}
	.source-title {
		font-family: var(--font-display);
		font-size: 15px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.03em;
	}
	.source-sub {
		display: flex;
		flex-wrap: wrap;
		gap: 5px;
	}
	.source-meta {
		display: flex;
		gap: 8px;
		align-items: center;
		flex-wrap: wrap;
	}
	.methods {
		font-family: var(--font-type);
		font-size: 10px;
		font-weight: 700;
		letter-spacing: 0.08em;
		color: var(--muted);
	}
	.pick-panel {
		text-align: center;
		padding: 34px 28px;
	}
	.pick-art {
		margin-bottom: 12px;
	}
	.pick-panel .lead {
		margin: 6px auto 16px;
		max-width: 52ch;
	}
	.tip-list {
		text-align: left;
		max-width: 52ch;
		margin: 0 auto;
		padding-left: 18px;
		display: flex;
		flex-direction: column;
		gap: 7px;
		color: var(--ink-dim);
		font-size: 13px;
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
		flex: 1 1 200px;
	}
	.section {
		margin-top: 18px;
		padding-top: 14px;
		border-top: 1px dashed var(--line-strong);
	}
	.section h3 {
		margin: 0 0 10px;
	}
	.endpoint-line {
		display: flex;
		align-items: center;
		gap: 8px;
		flex-wrap: wrap;
	}
	.endpoint {
		flex: 1;
		min-width: 220px;
		font-family: var(--font-mono);
		font-size: 12px;
		background: var(--field);
		border: 1px solid var(--line-strong);
		border-left: 3px solid var(--red-bright);
		border-radius: var(--radius);
		padding: 9px 11px;
		word-break: break-all;
	}
	.method-picker {
		display: flex;
		flex-wrap: wrap;
		gap: 6px;
	}
	.check-chip {
		display: inline-flex !important;
		align-items: center;
		gap: 5px;
		flex-direction: row !important;
		margin: 0 !important;
		padding: 6px 9px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--field);
		font-family: var(--font-mono) !important;
		font-size: 11.5px !important;
		font-weight: 600 !important;
		letter-spacing: 0 !important;
		color: var(--ink) !important;
		cursor: pointer;
		text-transform: none !important;
		user-select: none;
	}
	.check-chip input {
		width: auto;
		margin: 0;
		accent-color: var(--red-bright);
	}
	.check-chip.on {
		border-color: var(--red);
		background: var(--red-dim);
		color: var(--red);
	}
	.secret-line {
		display: flex;
		gap: 6px;
	}
	.secret-line input {
		flex: 1;
		min-width: 0;
	}
	.secret-line button {
		white-space: nowrap;
	}
	.secret-banner {
		margin-top: 10px;
		padding: 10px;
		border: 1px solid var(--red);
		border-radius: var(--radius);
		background: var(--red-dim);
		display: flex;
		flex-direction: column;
		gap: 6px;
		font-size: 12px;
	}
	.secret-banner code {
		font-size: 11.5px;
		word-break: break-all;
		background: var(--field);
		padding: 5px 7px;
		border-radius: var(--radius);
	}
	.sample-controls {
		display: flex;
		gap: 10px;
		align-items: center;
		margin-bottom: 8px;
		flex-wrap: wrap;
	}
	.sample-controls select {
		width: auto;
		min-width: 100px;
	}
	.sample {
		margin: 0 0 8px;
		font-family: var(--font-mono);
		font-size: 12px;
		line-height: 1.5;
		padding: 12px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--field);
		color: var(--ink);
		white-space: pre-wrap;
		word-break: break-word;
		box-shadow: inset 0 3px 0 var(--line-strong);
	}
	.hint {
		color: var(--muted);
		font-size: 12.5px;
		margin: 6px 0 0;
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
