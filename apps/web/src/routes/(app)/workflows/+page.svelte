<script>
	import { onMount } from 'svelte';
	import { wf } from '$lib/api.js';

	let name = '';
	let rows = [];
	let error = '';

	async function load() {
		error = '';
		try {
			const body = await wf.list();
			rows = body.data ?? [];
		} catch (e) {
			error = e.message;
		}
	}

	async function create() {
		error = '';
		try {
			const w = await wf.create(name);
			name = '';
			await load();
			window.location.href = `/workflows/${w.id}`;
		} catch (e) {
			error = e.message;
		}
	}

	onMount(load);
</script>

<h1>Workflows</h1>
<p class="lead">Draft, publish, and inspect workflow versions.</p>

{#if error}<p class="status-bad">{error}</p>{/if}

<div class="panel">
	<strong>New workflow</strong>
	<span class="row">
		<input type="text" placeholder="Workflow name" bind:value={name} />
		<button on:click={create} disabled={!name}>Create workflow</button>
	</span>
</div>

{#if rows.length}
	<table>
		<thead>
			<tr><th>Name</th><th>Status</th><th>Active version</th><th></th></tr>
		</thead>
		<tbody>
			{#each rows as w}
				<tr>
					<td>{w.name}</td>
					<td><span class="lamp {w.status === 'published' ? 'green' : 'amber'}">{w.status}</span></td>
					<td class="mono">{w.active_version ?? '—'}</td>
					<td><a class="open-link" href={`/workflows/${w.id}`}>Open builder →</a></td>
				</tr>
			{/each}
		</tbody>
	</table>
{:else}
	<div class="empty"><strong>No workflows yet</strong>Create one above to start building.</div>
{/if}

<style>
	.row {
		display: flex;
		gap: 10px;
		margin-top: 8px;
	}
	.row input {
		flex: 1;
	}
	.open-link {
		font-family: var(--font-type);
		font-size: 12px;
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
		color: var(--red);
		white-space: nowrap;
		text-decoration: underline;
		text-decoration-color: var(--line-strong);
		text-underline-offset: 3px;
	}
	.open-link:hover {
		color: var(--red-bright);
		text-decoration-color: var(--red-bright);
	}
</style>
