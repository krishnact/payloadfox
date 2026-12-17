<script>
	import { onMount } from 'svelte';
	import { tunnels, orgs } from '$lib/api.js';

	let projects = [];
	let agents = [];
	let error = '';
	let msg = '';

	let newName = '';
	let newProjectId = '';
	let registration = null;

	let selectedAgent = null;
	let services = [];
	let svcAlias = '';
	let svcTarget = '';
	let svcProto = 'http';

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
</script>

<h1>Tunnel agents</h1>
<p class="lead">
	The private track: an agent inside your network dials out, holds an mTLS stream, and only
	forwards to the service aliases you register below.
</p>

{#if error}<p class="status-bad">{error}</p>{/if}
{#if msg}<p class="status-ok">{msg}</p>{/if}

{#if registration}
	<div class="panel secret-panel">
		<strong>Registration token — copy it now</strong>
		<p class="hint">Run the agent with this token; it exchanges it for a short-lived certificate on first connect.</p>
		<code class="secret">PAYLOADFOX_AGENT_TOKEN={registration.registration_token}</code>
		<pre class="mono cmd">docker run -e PAYLOADFOX_AGENT_TOKEN={registration.registration_token} payloadfox/agent</pre>
		<button class="ghost small" on:click={() => (registration = null)}>Dismiss</button>
	</div>
{/if}

<div class="panel">
	<strong>Register a new agent</strong>
	{#if !projects.length}
		<p class="hint">Create a project in Settings first.</p>
	{:else}
		<div class="row">
			<div class="field">
				<label for="agent-name">Name</label>
				<input id="agent-name" type="text" placeholder="warehouse-vpc" bind:value={newName} />
			</div>
			<div class="field">
				<label for="agent-project">Project</label>
				<select id="agent-project" bind:value={newProjectId}>
					{#each projects as p}
						<option value={p.ID}>{p.Name}</option>
					{/each}
				</select>
			</div>
			<button on:click={register} disabled={!newName || !newProjectId}>Register</button>
		</div>
	{/if}
</div>

<div class="split">
	<div class="panel col">
		<strong>Agents</strong>
		{#if agents.length}
			<table>
				<thead><tr><th>Name</th><th>Status</th><th>Last heartbeat</th><th></th></tr></thead>
				<tbody>
					{#each agents as a}
						<tr class:row-sel={selectedAgent?.id === a.id}>
							<td>{a.name}</td>
							<td>
								<span class="lamp {a.status === 'online' ? 'green' : a.status === 'revoked' ? 'red' : 'grey'}"
									>{a.status}</span
								>
							</td>
							<td>{a.last_heartbeat_at ? new Date(a.last_heartbeat_at).toLocaleString() : 'never'}</td>
							<td class="actions">
								<button class="ghost small" on:click={() => openAgent(a)}>Services</button>
								{#if a.status !== 'revoked'}
									<button class="danger small" on:click={() => revoke(a.id)}>Revoke</button>
								{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		{:else}
			<div class="empty"><strong>No agents yet</strong>Register one above to reach inside your network.</div>
		{/if}
	</div>

	<div class="panel col">
		<strong>Service allowlist</strong>
		{#if !selectedAgent}
			<p class="hint">Select an agent to manage its service aliases.</p>
		{:else}
			<p class="hint">Aliases <code>{selectedAgent.name}</code> may forward to. Nothing else is reachable.</p>
			{#if services.length}
				<table>
					<thead><tr><th>Alias</th><th>Target</th><th></th></tr></thead>
					<tbody>
						{#each services as s}
							<tr>
								<td class="mono">{s.service_alias}</td>
								<td class="mono small">{s.target_protocol}://{s.target_address}</td>
								<td><button class="danger small" on:click={() => removeService(s.id)}>Remove</button></td>
							</tr>
						{/each}
					</tbody>
				</table>
			{/if}
			<div class="row" style="margin-top: 12px">
				<div class="field">
					<label for="svc-alias">Alias</label>
					<input id="svc-alias" type="text" placeholder="internal-billing" bind:value={svcAlias} />
				</div>
				<div class="field">
					<label for="svc-target">Target host:port</label>
					<input id="svc-target" type="text" placeholder="10.0.4.21:8080" bind:value={svcTarget} />
				</div>
				<div class="field" style="flex: 0 0 90px">
					<label for="svc-proto">Protocol</label>
					<select id="svc-proto" bind:value={svcProto}>
						<option value="http">http</option>
						<option value="https">https</option>
					</select>
				</div>
				<button on:click={addService} disabled={!svcAlias || !svcTarget}>Add</button>
			</div>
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
	.hint {
		color: var(--muted);
		font-size: 13px;
	}
	.actions {
		display: flex;
		gap: 6px;
	}
	.secret-panel {
		border-color: var(--brass);
	}
	.secret {
		display: block;
		margin: 10px 0;
		padding: 10px 12px;
		font-size: 12px;
		word-break: break-all;
	}
	.cmd {
		background: var(--iron-0);
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		padding: 10px 12px;
		font-size: 12px;
		overflow-x: auto;
	}
	tr.row-sel {
		background: rgba(201, 150, 69, 0.12);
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
