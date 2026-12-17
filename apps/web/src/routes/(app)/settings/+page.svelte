<script>
	import { onMount } from 'svelte';
	import { orgs } from '$lib/api.js';
	import { environments as envStore, activeOrgId } from '$lib/session.js';
	import { user as userStore } from '$lib/session.js';

	let projects = [];
	let members = [];
	let pendingInvites = [];
	let error = '';
	let msg = '';

	let newProjectName = '';
	let newEnvName = '';
	let newEnvProjectId = '';
	let inviteEmail = '';
	let inviteRole = 'developer';
	let lastInviteLink = '';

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

	async function loadProjects() {
		projects = (await run(() => orgs.listProjects()))?.data ?? [];
		if (!newEnvProjectId && projects.length) newEnvProjectId = projects[0].ID;
	}

	async function loadEnvironments() {
		const body = await run(() => orgs.listEnvironments());
		envStore.set(body?.data ?? []);
	}

	async function loadMembers() {
		const body = await run(() => orgs.listMembers());
		members = body?.members ?? [];
		pendingInvites = body?.pending_invites ?? [];
	}

	async function createProject() {
		const out = await run(() => orgs.createProject(newProjectName), 'project created');
		if (out) {
			newProjectName = '';
			await loadProjects();
		}
	}

	async function createEnvironment() {
		const out = await run(
			() => orgs.createEnvironment(newEnvName, newEnvProjectId),
			'environment created'
		);
		if (out) {
			newEnvName = '';
			await loadEnvironments();
		}
	}

	async function invite() {
		const out = await run(() => orgs.invite(inviteEmail, inviteRole), 'invite created');
		if (out) {
			lastInviteLink = `${window.location.origin}/accept-invite?token=${out.invite_token}`;
			inviteEmail = '';
			await loadMembers();
		}
	}

	async function removeMember(id) {
		if (!confirm('Remove this member from the organization?')) return;
		await run(() => orgs.removeMember(id), 'removed');
		await loadMembers();
	}

	onMount(() => {
		loadProjects();
		loadEnvironments();
		loadMembers();
	});
</script>

<h1>Settings</h1>
<p class="lead">Projects, environments, and who else is on this board.</p>

{#if error}<p class="status-bad">{error}</p>{/if}
{#if msg}<p class="status-ok">{msg}</p>{/if}

<div class="split">
	<div class="panel col">
		<strong>Projects</strong>
		{#if projects.length}
			<table>
				<thead><tr><th>Name</th><th>Slug</th></tr></thead>
				<tbody>
					{#each projects as p}
						<tr><td>{p.Name}</td><td class="mono">{p.Slug}</td></tr>
					{/each}
				</tbody>
			</table>
		{/if}
		<div class="row" style="margin-top: 12px">
			<div class="field">
				<label for="proj-name">New project</label>
				<input id="proj-name" type="text" placeholder="Mobile app" bind:value={newProjectName} />
			</div>
			<button on:click={createProject} disabled={!newProjectName}>Create</button>
		</div>
	</div>

	<div class="panel col">
		<strong>Environments</strong>
		{#if $envStore.length}
			<table>
				<thead><tr><th>Project</th><th>Name</th></tr></thead>
				<tbody>
					{#each $envStore as e}
						<tr><td>{e.ProjectName}</td><td class="mono">{e.Name}</td></tr>
					{/each}
				</tbody>
			</table>
		{/if}
		<div class="row" style="margin-top: 12px">
			<div class="field">
				<label for="env-name">New environment</label>
				<input id="env-name" type="text" placeholder="staging" bind:value={newEnvName} />
			</div>
			<div class="field" style="flex: 0 0 160px">
				<label for="env-project">Project</label>
				<select id="env-project" bind:value={newEnvProjectId}>
					{#each projects as p}
						<option value={p.ID}>{p.Name}</option>
					{/each}
				</select>
			</div>
			<button on:click={createEnvironment} disabled={!newEnvName || !newEnvProjectId}>Create</button>
		</div>
	</div>
</div>

<div class="panel">
	<strong>Members</strong>
	{#if members.length}
		<table>
			<thead><tr><th>Name</th><th>Email</th><th>Role</th><th></th></tr></thead>
			<tbody>
				{#each members as m}
					<tr>
						<td>{m.Name}</td>
						<td class="mono">{m.Email}</td>
						<td><span class="badge">{m.Role}</span></td>
						<td>
							{#if m.Email !== $userStore?.email}
								<button class="danger small" on:click={() => removeMember(m.ID)}>Remove</button>
							{/if}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	{/if}

	{#if pendingInvites.length}
		<h3 style="margin-top: 18px">Pending invites</h3>
		<table>
			<thead><tr><th>Email</th><th>Role</th><th>Expires</th></tr></thead>
			<tbody>
				{#each pendingInvites as inv}
					<tr>
						<td class="mono">{inv.email}</td>
						<td><span class="badge">{inv.role}</span></td>
						<td>{new Date(inv.expires_at).toLocaleDateString()}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	{/if}

	<div class="row" style="margin-top: 14px">
		<div class="field">
			<label for="invite-email">Invite by email</label>
			<input id="invite-email" type="email" placeholder="teammate@company.com" bind:value={inviteEmail} />
		</div>
		<div class="field" style="flex: 0 0 140px">
			<label for="invite-role">Role</label>
			<select id="invite-role" bind:value={inviteRole}>
				<option value="admin">admin</option>
				<option value="developer">developer</option>
				<option value="viewer">viewer</option>
			</select>
		</div>
		<button on:click={invite} disabled={!inviteEmail}>Send invite</button>
	</div>
	{#if lastInviteLink}
		<div class="invite-link">
			<label>Share this link (no email is sent yet):</label>
			<code>{lastInviteLink}</code>
		</div>
	{/if}
</div>

<style>
	.split {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 16px;
	}
	.col {
		margin: 0;
	}
	.invite-link {
		margin-top: 12px;
		padding: 10px 12px;
		background: var(--iron-0);
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
	}
	.invite-link label {
		margin-bottom: 6px;
	}
	.invite-link code {
		display: block;
		word-break: break-all;
		font-size: 12px;
	}
	@media (max-width: 900px) {
		.split {
			grid-template-columns: 1fr;
		}
	}
</style>
