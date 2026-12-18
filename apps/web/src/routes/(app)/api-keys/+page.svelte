<script>
	import { onMount } from 'svelte';
	import { keys, API_KEY_SCOPES } from '$lib/api.js';

	let rows = [];
	let error = '';
	let msg = '';
	let name = '';
	let selectedScopes = [];
	let newSecret = null;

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
		const body = await run(() => keys.list());
		rows = body?.data ?? [];
	}

	async function create() {
		if (!selectedScopes.length) {
			error = 'select at least one scope';
			return;
		}
		const out = await run(() => keys.create(name, selectedScopes), 'created');
		if (out) {
			newSecret = out;
			name = '';
			selectedScopes = [];
			await load();
		}
	}

	async function rotate(id) {
		const out = await run(() => keys.rotate(id), 'rotated');
		if (out) {
			newSecret = out;
			await load();
		}
	}

	async function revoke(id) {
		if (!confirm('Revoke this key? Anything using it will stop working immediately.')) return;
		await run(() => keys.revoke(id), 'revoked');
		await load();
	}

	function toggleScope(s) {
		selectedScopes = selectedScopes.includes(s)
			? selectedScopes.filter((x) => x !== s)
			: [...selectedScopes, s];
	}

	onMount(load);
</script>

<h1>API keys</h1>
<p class="lead">Bearer keys for SDKs and server-to-server ingestion. Secrets are shown once.</p>

{#if error}<p class="status-bad">{error}</p>{/if}
{#if msg}<p class="status-ok">{msg}</p>{/if}

{#if newSecret}
	<div class="panel secret-panel">
		<strong>New secret — copy it now</strong>
		<code class="secret">{newSecret.secret}</code>
		<p class="hint">This is the only time it's shown. Store it somewhere safe.</p>
		<button class="ghost small" on:click={() => (newSecret = null)}>Dismiss</button>
	</div>
{/if}

<div class="panel">
	<strong>New key</strong>
	<div class="field">
		<label for="key-name">Name</label>
		<input id="key-name" type="text" placeholder="ci-pipeline" bind:value={name} />
	</div>
	<div class="field">
		<label>Scopes</label>
		<div class="scopes">
			{#each API_KEY_SCOPES as s}
				<button
					type="button"
					class="chip {selectedScopes.includes(s) ? 'on' : ''}"
					on:click={() => toggleScope(s)}>{s}</button
				>
			{/each}
		</div>
	</div>
	<button on:click={create} disabled={!name || !selectedScopes.length}>Create key</button>
</div>

{#if rows.length}
	<table>
		<thead><tr><th>Name</th><th>Prefix</th><th>Scopes</th><th>Status</th><th></th></tr></thead>
		<tbody>
			{#each rows as k}
				<tr>
					<td>{k.name}</td>
					<td class="mono">{k.key_prefix}…</td>
					<td class="mono small">{(k.scopes ?? []).join(', ')}</td>
					<td>
						{#if k.revoked_at}
							<span class="lamp red">revoked</span>
						{:else if k.expires_at && new Date(k.expires_at) < new Date()}
							<span class="lamp amber">expired</span>
						{:else}
							<span class="lamp green">active</span>
						{/if}
					</td>
					<td class="actions">
						{#if !k.revoked_at}
							<button class="ghost small" on:click={() => rotate(k.id)}>Rotate</button>
							<button class="danger small" on:click={() => revoke(k.id)}>Revoke</button>
						{/if}
					</td>
				</tr>
			{/each}
		</tbody>
	</table>
{:else}
	<div class="empty"><strong>No API keys yet</strong>Create one above to let a server call PayloadFox.</div>
{/if}

<style>
	.scopes {
		display: flex;
		flex-wrap: wrap;
		gap: 6px;
	}
	.chip {
		font-family: var(--font-mono);
		font-size: 11px;
		text-transform: none;
		font-weight: 500;
		background: var(--field);
		border: 1px solid var(--line-strong);
		color: var(--muted);
		padding: 5px 10px;
		border-radius: var(--radius);
	}
	.chip.on {
		border-color: var(--red);
		color: var(--red);
		background: var(--red-dim);
	}
	.secret-panel {
		border-color: var(--red);
		border-left-width: 3px;
	}
	.secret {
		display: block;
		margin: 8px 0;
		padding: 10px 12px;
		font-size: 13px;
		word-break: break-all;
	}
	.hint {
		color: var(--muted);
		font-size: 12px;
		margin: 0 0 10px;
	}
	.actions {
		display: flex;
		gap: 6px;
	}
	.mono.small {
		font-size: 11px;
	}
</style>
