<script>
	import { onMount } from 'svelte';
	import { inv } from '$lib/api.js';

	let rows = [];
	let error = '';
	let msg = '';
	let name = '';
	let dtype = 'http';
	let target = '{"url":""}';
	let sel = null;
	let detail = null;
	let editName = '';
	let editStatus = 'enabled';
	let editTimeout = 10000;
	let attempt = null;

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

	function parseTarget() {
		try {
			return JSON.parse(target || '{}');
		} catch {
			error = 'target_config must be valid JSON';
			return null;
		}
	}

	async function load() {
		const body = await call(() => inv.listDestinations());
		if (body) rows = body.data ?? [];
	}

	async function create() {
		const t = parseTarget();
		if (!t) return;
		const out = await call(
			() => inv.createDestination({ name, destination_type: dtype, target_config: t }),
			'created'
		);
		if (out) {
			name = '';
			await load();
		}
	}

	async function select(id) {
		attempt = null;
		detail = await call(() => inv.getDestination(id));
		if (detail) {
			sel = id;
			editName = detail.name;
			editStatus = detail.status;
			editTimeout = detail.timeout_ms;
		}
	}

	async function save() {
		const out = await call(
			() => inv.patchDestination(sel, { name: editName, status: editStatus, timeout_ms: editTimeout }),
			'saved'
		);
		if (out) {
			detail = out;
			await load();
		}
	}

	async function remove() {
		if (!confirm('Delete this destination?')) return;
		const r = await call(() => inv.deleteDestination(sel), 'deleted');
		if (r !== null) {
			sel = null;
			detail = null;
			await load();
		}
	}

	async function test() {
		attempt = await call(() => inv.testDestination(sel), 'test attempt done');
	}

	onMount(load);
</script>

<h1>Destinations</h1>
<p class="lead">Delivery targets. Test sends one real attempt without storing history.</p>

{#if error}<p class="status-bad">{error}</p>{/if}
{#if msg}<p class="status-ok">{msg}</p>{/if}

<div class="panel">
	<strong>New destination</strong>
	<span class="row">
		<input type="text" placeholder="Name" bind:value={name} />
		<select bind:value={dtype}>
			<option value="http">http</option>
			<option value="tunnel">tunnel</option>
			<option value="redis">redis</option>
			<option value="nats">nats</option>
			<option value="kafka">kafka</option>
			<option value="rabbitmq">rabbitmq</option>
			<option value="mqtt">mqtt</option>
			<option value="postgres">postgres</option>
			<option value="mysql">mysql</option>
			<option value="mongo">mongo</option>
			<option value="s3">s3</option>
			<option value="minio">minio</option>
			<option value="sqs">sqs</option>
			<option value="pubsub">pubsub</option>
			<option value="slack">slack</option>
			<option value="discord">discord</option>
			<option value="email">email</option>
		</select>
		<button on:click={create} disabled={!name}>Create</button>
	</span>
	<textarea rows="3" cols="70" bind:value={target}></textarea>
</div>

{#if rows.length}
	<table>
		<thead><tr><th>Name</th><th>Type</th><th>Status</th><th></th></tr></thead>
		<tbody>
			{#each rows as d}
				<tr>
					<td>{d.name}</td>
					<td class="mono">{d.destination_type}</td>
					<td><span class="lamp {d.status === 'enabled' ? 'green' : d.status === 'disabled' ? 'grey' : 'amber'}">{d.status}</span></td>
					<td><button class="ghost small" on:click={() => select(d.id)}>Open</button></td>
				</tr>
			{/each}
		</tbody>
	</table>
{:else}
	<div class="empty"><strong>No destinations yet</strong>Create one above to start routing events somewhere.</div>
{/if}

{#if detail}
	<div class="panel">
		<strong>Destination detail</strong>
		<p>Public key: <code>{detail.public_key}</code></p>
		<span class="row">
			<input type="text" bind:value={editName} />
			<select bind:value={editStatus}>
				<option value="enabled">enabled</option>
				<option value="disabled">disabled</option>
				<option value="degraded">degraded</option>
				<option value="unreachable">unreachable</option>
				<option value="unknown">unknown</option>
			</select>
			<input type="number" min="1" bind:value={editTimeout} />
			<button on:click={save}>Save</button>
			<button on:click={test}>Send test</button>
			<button on:click={remove}>Delete</button>
		</span>
		{#if attempt}
			<p>attempt #{attempt.attempt_number} · status <code>{attempt.response_status ?? '—'}</code> ·
				latency {attempt.latency_ms} ms · error <code>{attempt.error_message ?? attempt.error_code ?? 'none'}</code></p>
		{/if}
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
	select,
	input[type='number'] {
		font: inherit;
		padding: 8px 10px;
		border: 1px solid var(--line);
		border-radius: 6px;
	}
	textarea {
		font-family: ui-monospace, monospace;
		font-size: 13px;
		width: 100%;
		border: 1px solid var(--line);
		border-radius: 6px;
		padding: 8px;
		margin-top: 8px;
	}
</style>
