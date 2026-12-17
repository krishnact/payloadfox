<script>
	import { onMount } from 'svelte';
	import { inv, API_BASE } from '$lib/api.js';

	let rows = [];
	let error = '';
	let msg = '';
	let name = '';
	let stype = 'webhook';
	let sel = null;
	let detail = null;
	let editName = '';
	let editStatus = 'enabled';
	let secret = '';

	async function call(fn, okMsg) {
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
		const body = await call(() => inv.listSources());
		if (body) rows = body.data ?? [];
	}

	async function create() {
		const out = await call(() => inv.createSource({ name, source_type: stype }), 'created');
		if (out) {
			name = '';
			await load();
		}
	}

	async function select(id) {
		secret = '';
		detail = await call(() => inv.getSource(id));
		if (detail) {
			sel = id;
			editName = detail.name;
			editStatus = detail.status;
		}
	}

	async function save() {
		const out = await call(
			() => inv.patchSource(sel, { name: editName, status: editStatus }),
			'saved'
		);
		if (out) {
			detail = out;
			await load();
		}
	}

	async function remove() {
		if (!confirm('Delete this source?')) return;
		const r = await call(() => inv.deleteSource(sel), 'deleted');
		if (r !== null) {
			sel = null;
			detail = null;
			await load();
		}
	}

	onMount(load);

	async function rotate() {
		const out = await call(() => inv.rotateSource(sel), 'secret rotated');
		if (out) secret = out.secret;
	}
</script>

<h1>Sources</h1>
<p class="lead">Ingestion endpoints for this environment. Each has its own signing secret.</p>

{#if error}<p class="status-bad">{error}</p>{/if}
{#if msg}<p class="status-ok">{msg}</p>{/if}

<div class="panel">
	<strong>New source</strong>
	<span class="row">
		<input type="text" placeholder="Name" bind:value={name} />
		<select bind:value={stype}>
			<option value="webhook">webhook</option>
			<option value="rest">rest</option>
			<option value="sdk">sdk</option>
			<option value="internal">internal</option>
			<option value="scheduled">scheduled</option>
		</select>
		<button on:click={create} disabled={!name}>Create</button>
	</span>
</div>

{#if rows.length}
	<table>
		<thead><tr><th>Name</th><th>Type</th><th>Endpoint key</th><th>Status</th><th></th></tr></thead>
		<tbody>
			{#each rows as s}
				<tr>
					<td>{s.Name ?? s.name}</td>
					<td class="mono">{s.Type ?? s.source_type}</td>
					<td><code>{s.EndpointKey ?? s.endpoint_key}</code></td>
					<td><span class="lamp {(s.Status ?? s.status) === 'enabled' ? 'green' : 'grey'}">{s.Status ?? s.status}</span></td>
					<td><button class="ghost small" on:click={() => select(s.ID ?? s.id)}>Open</button></td>
				</tr>
			{/each}
		</tbody>
	</table>
{:else}
	<div class="empty"><strong>No sources yet</strong>Create one above to get an ingestion endpoint.</div>
{/if}

{#if detail}
	<div class="panel">
		<strong>Source detail</strong>
		<p>Ingest URL: <code>{API_BASE}/v1/sources/{detail.endpoint_key}/events</code></p>
		<span class="row">
			<input type="text" bind:value={editName} />
			<select bind:value={editStatus}>
				<option value="enabled">enabled</option>
				<option value="disabled">disabled</option>
			</select>
			<button on:click={save}>Save</button>
			<button on:click={rotate}>Rotate secret</button>
			<button on:click={remove}>Delete</button>
		</span>
		{#if secret}<p>New secret (shown once): <code>{secret}</code></p>{/if}
	</div>
{/if}

<style>
	.row {
		display: flex;
		gap: 8px;
		flex-wrap: wrap;
		align-items: center;
		margin-top: 8px;
	}
	select {
		font: inherit;
		padding: 8px 10px;
		border: 1px solid var(--line);
		border-radius: 6px;
	}
</style>
