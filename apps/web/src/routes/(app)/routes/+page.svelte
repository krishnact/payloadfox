<script>
	import { onMount } from 'svelte';
	import { inv } from '$lib/api.js';

	let rows = [];
	let error = '';
	let msg = '';
	let name = '';
	let source = '';
	let dests = '';
	let sel = null;
	let detail = null;
	let editName = '';
	let editPriority = 100;
	let editStatus = 'enabled';
	let testPayload = '{}';
	let testOut = null;

	// Fan-out modes the delivery engine actually executes; 'load_balanced' is
	// schema-legal but unimplemented and the API rejects it, so we must not
	// offer it here.
	const destModes = ['parallel', 'sequential'];
	let mode = 'parallel';
	let editMode = 'parallel';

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
		const body = await call(() => inv.listRoutes());
		if (body) rows = body.data ?? [];
	}

	async function create() {
		const out = await call(
			() =>
				inv.createRoute({
					name,
					source,
					destinations: dests.split(',').map((s) => s.trim()).filter(Boolean),
					destination_mode: mode
				}),
			'created'
		);
		if (out) {
			name = '';
			source = '';
			dests = '';
			mode = 'parallel';
			await load();
		}
	}

	async function select(id) {
		testOut = null;
		detail = await call(() => inv.getRoute(id));
		if (detail) {
			sel = id;
			editName = detail.name;
			editPriority = detail.priority;
			editStatus = detail.status;
			// Legacy rows may carry an unimplemented mode (e.g. load_balanced).
			// Keep it visible in the select so the value is honest; the user
			// moves it to a supported mode from there.
			editMode = detail.destination_mode ?? 'parallel';
		}
	}

	async function save() {
		const out = await call(
			() =>
				inv.patchRoute(sel, {
					name: editName,
					priority: Number(editPriority),
					status: editStatus,
					destination_mode: editMode
				}),
			'saved'
		);
		if (out) {
			detail = out;
			await load();
		}
	}

	async function remove() {
		if (!confirm('Delete this route?')) return;
		const r = await call(() => inv.deleteRoute(sel), 'deleted');
		if (r !== null) {
			sel = null;
			detail = null;
			await load();
		}
	}

	async function toggle() {
		const fn =
			detail.status === 'enabled'
				? () => inv.disableRoute(sel)
				: () => inv.enableRoute(sel);
		const out = await call(fn, 'toggled');
		if (out) {
			detail = out;
			editStatus = out.status;
			await load();
		}
	}

	onMount(load);

	async function test() {
		let p;
		try {
			p = JSON.parse(testPayload || '{}');
		} catch {
			error = 'payload must be valid JSON';
			return;
		}
		testOut = await call(() => inv.testRoute(sel, p), 'dry-run done');
	}
</script>

<h1>Routes</h1>
<p class="lead">Fan-out and conditional routing. Destination refs are public keys, comma-separated.</p>

{#if error}<p class="status-bad">{error}</p>{/if}
{#if msg}<p class="status-ok">{msg}</p>{/if}

<div class="panel">
	<strong>New route</strong>
	<span class="row">
		<input type="text" placeholder="Name" bind:value={name} />
		<input type="text" placeholder="Source ref" bind:value={source} />
		<input type="text" placeholder="dest_key_1, dest_key_2" bind:value={dests} />
		<!-- Only modes the delivery engine executes are offered; the API
		     rejects the rest (see internal/delivery/modes.go). -->
		<select bind:value={mode} title="Destination fan-out mode">
			{#each destModes as m}
				<option value={m}>{m}</option>
			{/each}
		</select>
		<button on:click={create} disabled={!name || !source}>Create</button>
	</span>
	<p class="hint">parallel: all destinations fire at once · sequential: one at a time in destination order, a permanent failure cancels the rest</p>
</div>

{#if rows.length}
	<table>
		<thead><tr><th>Name</th><th>Priority</th><th>Destinations</th><th>Status</th><th></th></tr></thead>
		<tbody>
			{#each rows as r}
				<tr>
					<td>{r.name}</td>
					<td>{r.priority}</td>
					<td class="mono">{r.destinations}</td>
					<td><span class="lamp {r.status === 'enabled' ? 'green' : 'grey'}">{r.status}</span></td>
					<td><button class="ghost small" on:click={() => select(r.id)}>Open</button></td>
				</tr>
			{/each}
		</tbody>
	</table>
{:else}
	<div class="empty"><strong>No routes yet</strong>Create one above to connect a source to its destinations.</div>
{/if}

{#if detail}
	<div class="panel">
		<strong>Route detail</strong>
		<p>Public key: <code>{detail.public_key}</code> · mode <code>{detail.match_mode}/{detail.destination_mode}</code></p>
		<p>Destinations:</p>
		<ul>
			{#each detail.destination_refs as d}
				<li><code>{d.public_key}</code> (order {d.execution_order}, {d.is_enabled ? 'on' : 'off'})</li>
			{/each}
		</ul>
		<span class="row">
			<input type="text" bind:value={editName} />
			<input type="number" bind:value={editPriority} />
			<select bind:value={editMode} title="Destination fan-out mode">
				{#each [...new Set([...destModes, editMode])] as m}
					<option value={m}>{m}</option>
				{/each}
			</select>
			<button on:click={save}>Save</button>
			<button on:click={toggle}>{detail.status === 'enabled' ? 'Disable' : 'Enable'}</button>
			<button on:click={remove}>Delete</button>
		</span>
		<span class="row">
			<textarea rows="2" cols="50" bind:value={testPayload}></textarea>
			<button on:click={test}>Dry-run test</button>
		</span>
		{#if testOut}
			<p>matched: <code>{JSON.stringify(testOut.matched)}</code> ·
				destinations: <code>{JSON.stringify(testOut.matched_destination_ids)}</code></p>
		{/if}
	</div>
{/if}

<style>
	.hint {
		color: var(--muted, #6b7280);
		font-size: 12px;
		margin: 6px 0 0;
	}
	.row {
		display: flex;
		gap: 8px;
		flex-wrap: wrap;
		align-items: center;
		margin-top: 8px;
	}
	input[type='number'] {
		font: inherit;
		padding: 8px 10px;
		border: 1px solid var(--line);
		border-radius: 6px;
		width: 110px;
	}
	textarea {
		font-family: ui-monospace, monospace;
		font-size: 13px;
		border: 1px solid var(--line);
		border-radius: 6px;
		padding: 8px;
	}
</style>
