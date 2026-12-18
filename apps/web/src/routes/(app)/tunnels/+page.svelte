<script>
	import { onMount } from 'svelte';
	import { tunnels, orgs, API_BASE } from '$lib/api.js';
	import Icon from '$lib/components/Icon.svelte';
	import CopyButton from '$lib/components/CopyButton.svelte';
	import SelectMenu from '$lib/components/SelectMenu.svelte';

	let projects = [];
	let agents = [];
	let error = '';
	let msg = '';

	let newName = '';
	let newProjectId = '';
	let registration = null;
	let cmdTab = 'agent-image';

	let selectedAgent = null;
	let services = [];
	let svcAlias = '';
	let svcTarget = '';
	let svcProto = 'http';

	let agentImage = 'ghcr.io/stacklab-cs/payloadfox-agent:latest';

	function flash(text) {
		msg = text;
		setTimeout(() => {
			if (msg === text) msg = '';
		}, 2800);
	}
	async function run(fn, okMsg) {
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
		projects = (await run(() => orgs.listProjects()))?.data ?? [];
		if (!newProjectId && projects.length) newProjectId = projects[0].ID;
		agents = (await run(() => tunnels.listAgents()))?.data ?? [];
	}

	async function register() {
		const out = await run(
			() => tunnels.registerAgent(newName, newProjectId),
			'agent registered — copy the token below'
		);
		if (out) {
			registration = out;
			newName = '';
			await load();
		}
	}

	async function revoke(id) {
		if (!confirm('Revoke this agent? Its certificate stops working immediately.')) return;
		await run(() => tunnels.revokeAgent(id), 'revoked');
		if (selectedAgent?.id === id) selectedAgent = null;
		await load();
	}

	async function openAgent(a) {
		selectedAgent = a;
		services = (await run(() => tunnels.listServices(a.id)))?.data ?? [];
	}

	async function addService() {
		const out = await run(
			() =>
				tunnels.registerService(selectedAgent.id, {
					service_alias: svcAlias,
					target_address: svcTarget,
					target_protocol: svcProto
				}),
			'service registered'
		);
		if (out) {
			svcAlias = '';
			svcTarget = '';
			await openAgent(selectedAgent);
		}
	}

	async function removeService(svcId) {
		await run(() => tunnels.deleteService(selectedAgent.id, svcId), 'removed');
		await openAgent(selectedAgent);
	}

	onMount(load);

	$: token = registration?.registration_token ?? '';
	$: dockerAgentCmd = `docker run -d --name payloadfox-agent --restart unless-stopped \\\n  -e PAYLOADFOX_SERVER=${API_BASE} \\\n  -e PAYLOADFOX_AGENT_TOKEN=${token} \\\n  -v payloadfox-agent-data:/data \\\n  ${agentImage}`;
	$: dockerCoreCmd = `docker run -d --name payloadfox-agent --restart unless-stopped \\\n  --entrypoint /tunnel-agent \\\n  -e PAYLOADFOX_SERVER=${API_BASE} \\\n  -e PAYLOADFOX_AGENT_TOKEN=${token} \\\n  -v payloadfox-agent-data:/data \\\n  ghcr.io/stacklab-cs/payloadfox:latest`;
	$: buildLocalCmd = `# from the PayloadFox repository root\ndocker build -f deployments/docker/Dockerfile.agent -t payloadfox-agent .\ndocker run -d --name payloadfox-agent --restart unless-stopped \\\n  -e PAYLOADFOX_SERVER=${API_BASE} \\\n  -e PAYLOADFOX_AGENT_TOKEN=${token} \\\n  -v payloadfox-agent-data:/data payloadfox-agent`;
	$: binaryCmd = `PAYLOADFOX_SERVER=${API_BASE} \\\nPAYLOADFOX_AGENT_DIR=./var/agent \\\ngo run ./agents/tunnel -token ${token}`;
	$: activeCmd =
		cmdTab === 'agent-image'
			? dockerAgentCmd
			: cmdTab === 'core-image'
				? dockerCoreCmd
				: cmdTab === 'build'
					? buildLocalCmd
					: binaryCmd;
</script>

<div class="page-head">
	<div>
		<h1>Tunnel agents</h1>
		<p class="lead">Reach private services without opening an inbound port. An agent inside your network dials out, keeps one mTLS stream open, and only forwards to the service aliases you allowlist.</p>
	</div>
	<div class="head-actions">
		<a class="btn ghost small" href="/destinations">Tunnel destinations →</a>
	</div>
</div>

{#if error}<p class="status-bad">{error}</p>{/if}
{#if msg}<p class="status-ok">{msg}</p>{/if}

<ol class="how-strip">
	<li class="how-step">
		<span class="step-n">01</span>
		<Icon name="ship" size={18} badge />
		<div>
			<strong>Register the agent</strong>
			<p>Create an agent record below. You get a single-use <code>pft_…</code> registration token that expires in 24 hours.</p>
		</div>
	</li>
	<li class="how-step">
		<span class="step-n">02</span>
		<Icon name="lock" size={18} badge />
		<div>
			<strong>Run the agent inside your network</strong>
			<p>It exchanges the token for an mTLS certificate from PayloadFox's private CA, then dials the gateway on port 8443 outbound. No inbound firewall rule.</p>
		</div>
	</li>
	<li class="how-step">
		<span class="step-n">03</span>
		<Icon name="destination" size={18} badge />
		<div>
			<strong>Allowlist a service &amp; deliver</strong>
			<p>Add an alias like <code>internal-billing → 10.0.4.21:8080</code>, then create a <strong>Tunnel</strong> destination pointing at that alias.</p>
		</div>
	</li>
</ol>

{#if registration}
	<div class="panel secret-panel">
		<div class="detail-head">
			<div class="detail-title">
				<Icon name="key" size={19} badge />
				<div>
					<strong>Registration token — shown once</strong>
					<span class="muted">For agent <span class="mono">{registration.public_id}</span> · expires in 24h · single use</span>
				</div>
			</div>
			<button class="ghost small" on:click={() => (registration = null)}>Dismiss</button>
		</div>
		<div class="token-line">
			<code class="code-chip token">{token}</code>
			<CopyButton text={token} label="Copy token" small />
		</div>
		<div class="tabs">
			<button class="tab" class:on={cmdTab === 'agent-image'} on:click={() => (cmdTab = 'agent-image')}>Agent image</button>
			<button class="tab" class:on={cmdTab === 'core-image'} on:click={() => (cmdTab = 'core-image')}>Existing core image</button>
			<button class="tab" class:on={cmdTab === 'build'} on:click={() => (cmdTab = 'build')}>Build locally</button>
			<button class="tab" class:on={cmdTab === 'binary'} on:click={() => (cmdTab = 'binary')}>Go binary</button>
		</div>
		<pre class="cmd">{activeCmd}</pre>
		<div class="toolbar"><CopyButton text={activeCmd} label="Copy command" small /></div>
		<p class="hint">
			{#if cmdTab === 'agent-image'}
				Dedicated agent image published by the release workflow. Until a release tag includes it, run `docker build` locally (tab “Build locally”) or use the existing core image tab.
			{:else if cmdTab === 'core-image'}
				The published core image already bundles <code>/tunnel-agent</code>; <code>--entrypoint /tunnel-agent</code> selects it.
			{:else if cmdTab === 'build'}
				Builds from this repository's <code>deployments/docker/Dockerfile.agent</code> — works offline without pulling an agent image.
			{:else}
				Runs the Go source directly when Go 1.27+ is installed on the private host.
			{/if}
			The agent persists its certificate in the mounted volume; later restarts need no token. Make sure <code>PAYLOADFOX_SERVER</code> is reachable from the agent host and <code>TUNNEL_PUBLIC_ADDR</code> on the server points at the worker's public gateway host:8443.
		</p>
	</div>
{/if}

<div class="panel register-panel">
	<strong>Register a new agent</strong>
	{#if !projects.length}
		<p class="hint">Create a project in <a href="/settings">Settings</a> first.</p>
	{:else}
		<div class="row">
			<div class="field">
				<label for="agent-name">Agent name</label>
				<input id="agent-name" type="text" placeholder="warehouse-vpc" bind:value={newName} />
			</div>
			<div class="field">
				<label for="agent-project">Project</label>
				<SelectMenu
					id="agent-project"
					value={newProjectId}
					options={projects.map((p) => ({ value: p.ID, label: p.Name }))}
					onchange={(v) => (newProjectId = v)}
				/>
			</div>
			<button class="primary" on:click={register} disabled={!newName || !newProjectId}>
				<Icon name="plus" size={14} /> Register agent
			</button>
		</div>
	{/if}
</div>

<div class="split">
	<div class="panel col">
		<strong>Agents</strong>
		{#if agents.length}
			<div class="agent-list">
				{#each agents as a (a.id)}
					<div class="agent-card" class:on={selectedAgent?.id === a.id}>
						<Icon name="tunnel" size={18} badge />
						<button class="agent-main" on:click={() => openAgent(a)}>
							<strong>{a.name}</strong>
							<span class="agent-meta">
								<span class="mono">{a.public_id}</span>
								<span>· {a.version ? 'v' + a.version : 'version unknown'}</span>
								<span>· last seen {a.last_heartbeat_at ? new Date(a.last_heartbeat_at).toLocaleString() : 'never'}</span>
							</span>
						</button>
						<span class="lamp {a.status === 'online' ? 'green' : a.status === 'revoked' ? 'red' : 'grey'}">{a.status}</span>
						<div class="agent-actions">
							<button class="ghost small" on:click={() => openAgent(a)}>Services</button>
							{#if a.status !== 'revoked'}
								<button class="danger small" on:click={() => revoke(a.id)}>Revoke</button>
							{/if}
						</div>
					</div>
				{/each}
			</div>
		{:else}
			<div class="empty">
				<strong>No agents yet</strong>
				Register one above, run the command on a host inside your network, and it will show up online here.
			</div>
		{/if}
	</div>

	<div class="panel col">
		<strong>Service allowlist</strong>
		{#if !selectedAgent}
			<p class="hint">Select an agent on the left to manage the aliases it may forward to. Nothing outside the allowlist is reachable.</p>
		{:else}
			<div class="svc-head">
				<Icon name="tunnel" size={16} badge />
				<div>
					<strong>{selectedAgent.name}</strong>
					<span class="muted">Aliases this agent may dial</span>
				</div>
			</div>
			{#if services.length}
				<table>
					<thead><tr><th>Alias</th><th>Target</th><th>Protocol</th><th></th></tr></thead>
					<tbody>
						{#each services as s (s.id)}
							<tr>
								<td class="mono">{s.service_alias}</td>
								<td class="mono small">{s.target_address}</td>
								<td><span class="pill blue">{s.target_protocol}</span></td>
								<td><button class="danger small" on:click={() => removeService(s.id)}>Remove</button></td>
							</tr>
						{/each}
					</tbody>
				</table>
			{:else}
				<p class="hint">No service aliases yet. Add one below, then restart the agent container if it was already running so it learns the new alias list.</p>
			{/if}
			<div class="row" style="margin-top: 12px">
				<div class="field">
					<label for="svc-alias">Service alias</label>
					<input id="svc-alias" type="text" placeholder="internal-billing" bind:value={svcAlias} />
				</div>
				<div class="field">
					<label for="svc-target">Target host:port</label>
					<input id="svc-target" type="text" placeholder="10.0.4.21:8080" bind:value={svcTarget} />
				</div>
				<div class="field" style="flex: 0 0 110px">
					<label for="svc-proto">Protocol</label>
					<SelectMenu
						id="svc-proto"
						value={svcProto}
						options={['http', 'https']}
						onchange={(v) => (svcProto = v)}
					/>
				</div>
				<button class="primary" on:click={addService} disabled={!svcAlias || !svcTarget}>
					<Icon name="plus" size={13} /> Add alias
				</button>
			</div>
			<p class="hint">Then create a destination of type <strong>Tunnel</strong> on the Destinations page and pick this alias in its Service field.</p>
		{/if}
	</div>
</div>

<style>
	.how-strip {
		list-style: none;
		margin: 0 0 18px;
		padding: 0;
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 12px;
	}
	.how-step {
		display: flex;
		gap: 10px;
		align-items: flex-start;
		padding: 13px;
		border: 1px solid var(--line-strong);
		border-top: 2px solid var(--ink);
		border-radius: var(--radius-lg);
		background: var(--paper-1);
		box-shadow: var(--shadow-plate);
	}
	.step-n {
		font-family: var(--font-display);
		font-size: 13px;
		font-weight: 600;
		color: var(--red);
		letter-spacing: 0.05em;
		margin-top: 2px;
	}
	.how-step strong {
		display: block;
		font-family: var(--font-display);
		font-size: 14px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.04em;
		margin-bottom: 3px;
	}
	.how-step p {
		margin: 0;
		font-size: 12.5px;
		color: var(--muted);
		line-height: 1.45;
	}
	.secret-panel {
		border-color: var(--red);
		border-left-width: 3px;
		animation: pf-rise 0.2s ease both;
	}
	.detail-head {
		display: flex;
		justify-content: space-between;
		align-items: flex-start;
		gap: 12px;
		flex-wrap: wrap;
		padding-bottom: 10px;
		margin-bottom: 10px;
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
		font-size: 17px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.03em;
	}
	.detail-title .muted {
		font-size: 11.5px;
	}
	.token-line {
		display: flex;
		align-items: center;
		gap: 8px;
		flex-wrap: wrap;
		margin-bottom: 10px;
	}
	.token {
		font-size: 12px;
		padding: 6px 9px;
	}
	.tabs {
		display: flex;
		gap: 5px;
		flex-wrap: wrap;
		margin-bottom: 8px;
	}
	.tab {
		font-family: var(--font-type);
		font-size: 10.5px;
		font-weight: 700;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		padding: 6px 9px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--paper-2);
		color: var(--ink-dim);
	}
	.tab.on {
		background: var(--ink);
		color: var(--paper-1);
		border-color: var(--ink);
	}
	.cmd {
		background: var(--field);
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		box-shadow: inset 0 3px 0 var(--red-bright);
		padding: 12px;
		font-family: var(--font-mono);
		font-size: 12px;
		line-height: 1.55;
		overflow-x: auto;
		color: var(--ink);
		white-space: pre-wrap;
		word-break: break-word;
		margin: 0 0 8px;
	}
	.row {
		display: flex;
		gap: 10px;
		flex-wrap: wrap;
		align-items: flex-end;
	}
	.row .field {
		flex: 1 1 160px;
		margin-bottom: 0;
	}
	.register-panel .row {
		margin-top: 4px;
	}
	.split {
		display: grid;
		grid-template-columns: minmax(0, 1.15fr) minmax(0, 1fr);
		gap: 18px;
		align-items: start;
	}
	.col {
		margin: 0;
	}
	.agent-list {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.agent-card {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 10px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius-lg);
		background: var(--field);
		flex-wrap: wrap;
	}
	.agent-card.on {
		border-color: var(--red);
		box-shadow: inset 3px 0 0 var(--red-bright);
	}
	.agent-main {
		flex: 1;
		min-width: 160px;
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 2px;
		background: transparent;
		border: none;
		padding: 0;
		text-align: left;
		text-transform: none;
		letter-spacing: 0;
		font-family: var(--font-body);
		font-weight: 400;
		color: var(--ink);
	}
	.agent-main:hover {
		background: transparent;
	}
	.agent-main strong {
		font-family: var(--font-display);
		font-size: 14px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.03em;
	}
	.agent-meta {
		display: flex;
		flex-wrap: wrap;
		gap: 4px;
		font-size: 10.5px;
		color: var(--muted);
	}
	.agent-actions {
		display: flex;
		gap: 5px;
	}
	.svc-head {
		display: flex;
		align-items: center;
		gap: 8px;
		margin-bottom: 10px;
	}
	.svc-head strong {
		display: block;
		font-family: var(--font-display);
		font-size: 15px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.03em;
	}
	.svc-head .muted {
		font-size: 11px;
	}
	.hint {
		color: var(--muted);
		font-size: 12.5px;
		margin: 6px 0 0;
		line-height: 1.45;
	}
	.mono.small {
		font-size: 11px;
	}
	@media (max-width: 960px) {
		.how-strip,
		.split {
			grid-template-columns: 1fr;
		}
	}
</style>
