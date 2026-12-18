<script>
	import { onMount } from 'svelte';
	import { orgs } from '$lib/api.js';
	import { environments as envStore, activeOrgId } from '$lib/session.js';
	import { user as userStore } from '$lib/session.js';
	import Icon from '$lib/components/Icon.svelte';
	import CopyButton from '$lib/components/CopyButton.svelte';
	import SelectMenu from '$lib/components/SelectMenu.svelte';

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
	let lastInvite = null;
	let inviting = false;

	// SMTP settings
	let email = {
		host: '',
		port: 587,
		encryption: 'starttls',
		from: '',
		username: '',
		password: '',
		has_password: false,
		configured: false
	};
	let emailPassword = '';
	let clearPassword = false;
	let savingEmail = false;
	let testingEmail = false;
	let emailLoaded = false;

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
	async function loadEmail() {
		const cfg = await run(() => orgs.emailSettings());
		if (cfg) {
			email = { ...email, ...cfg };
			emailPassword = '';
			clearPassword = false;
			emailLoaded = true;
		}
	}

	async function createProject() {
		const out = await run(() => orgs.createProject(newProjectName), 'project created');
		if (out) {
			newProjectName = '';
			await loadProjects();
		}
	}
	async function createEnvironment() {
		const out = await run(() => orgs.createEnvironment(newEnvName, newEnvProjectId), 'environment created');
		if (out) {
			newEnvName = '';
			await loadEnvironments();
		}
	}
	async function invite() {
		inviting = true;
		const out = await run(() => orgs.invite(inviteEmail, inviteRole));
		inviting = false;
		if (out) {
			lastInvite = {
				email: out.email ?? inviteEmail,
				role: out.role ?? inviteRole,
				link: out.invite_url ?? `${window.location.origin}/accept-invite?token=${out.invite_token}`,
				emailSent: !!out.email_sent,
				emailError: out.email_error || ''
			};
			inviteEmail = '';
			flash(out.email_sent ? 'invite emailed' : 'invite created — share the link');
			await loadMembers();
		}
	}
	async function removeMember(id) {
		if (!confirm('Remove this member from the organization?')) return;
		await run(() => orgs.removeMember(id), 'removed');
		await loadMembers();
	}

	async function saveEmail() {
		savingEmail = true;
		const payload = {
			host: email.host,
			port: Number(email.port) || 587,
			encryption: email.encryption,
			from: email.from,
			username: email.username,
			password: emailPassword,
			clear_password: clearPassword
		};
		const out = await run(() => orgs.saveEmailSettings(payload), 'SMTP settings saved');
		savingEmail = false;
		if (out) {
			email = { ...email, ...out };
			emailPassword = '';
			clearPassword = false;
		}
	}
	async function testEmail() {
		testingEmail = true;
		const out = await run(() => orgs.testEmailSettings());
		testingEmail = false;
		if (out) flash(`test email sent to ${out.sent_to}`);
	}

	onMount(() => {
		loadProjects();
		loadEnvironments();
		loadMembers();
		loadEmail();
	});
</script>

<div class="page-head">
	<div>
		<h1>Settings</h1>
		<p class="lead">Projects, environments, team access, and the SMTP sender used for invite emails.</p>
	</div>
</div>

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
			<button class="primary" on:click={createProject} disabled={!newProjectName}><Icon name="plus" size={13} /> Create</button>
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
				<SelectMenu
					id="env-project"
					value={newEnvProjectId}
					options={projects.map((p) => ({ value: p.ID, label: p.Name }))}
					onchange={(v) => (newEnvProjectId = v)}
				/>
			</div>
			<button class="primary" on:click={createEnvironment} disabled={!newEnvName || !newEnvProjectId}><Icon name="plus" size={13} /> Create</button>
		</div>
	</div>
</div>

<div class="panel">
	<div class="panel-head-row">
		<strong>Members &amp; invites</strong>
		<span class="pill">{$userStore?.email ?? ''}</span>
	</div>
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

	<div class="invite-form">
		<div class="field">
			<label for="invite-email">Invite by email</label>
			<input id="invite-email" type="email" placeholder="teammate@company.com" bind:value={inviteEmail} />
		</div>
		<div class="field" style="flex: 0 0 150px">
			<label for="invite-role">Role</label>
			<SelectMenu
				id="invite-role"
				value={inviteRole}
				options={['admin', 'developer', 'viewer']}
				onchange={(v) => (inviteRole = v)}
			/>
		</div>
		<button class="primary" on:click={invite} disabled={!inviteEmail || inviting}>
			<Icon name="link" size={13} /> {inviting ? 'Sending…' : email.configured ? 'Send invite email' : 'Create invite link'}
		</button>
	</div>
	<p class="hint">
		{#if email.configured}
			Invites are emailed through your SMTP server below and also produce a shareable link as backup.
		{:else}
			SMTP is not configured yet, so invites are created as a shareable link. Configure SMTP below to send emails automatically.
			<a href="#email">Configure SMTP ↓</a>
		{/if}
	</p>

	{#if lastInvite}
		<div class="invite-result" class:sent={lastInvite.emailSent}>
			<div class="ir-head">
				<Icon name={lastInvite.emailSent ? 'email' : 'link'} size={16} badge />
				<div>
					<strong>{lastInvite.emailSent ? 'Invite email sent' : 'Share this invite link'}</strong>
					<span class="muted">
						{lastInvite.emailSent
							? `${lastInvite.email} · role ${lastInvite.role}`
							: `${lastInvite.email} · role ${lastInvite.role}${lastInvite.emailError ? ' · email failed: ' + lastInvite.emailError : ''}`}
					</span>
				</div>
			</div>
			<div class="link-line">
				<code>{lastInvite.link}</code>
				<CopyButton text={lastInvite.link} label="Copy link" small />
			</div>
		</div>
	{/if}
</div>

<div class="panel" id="email">
	<div class="panel-head-row">
		<div>
			<strong>Email delivery (SMTP)</strong>
			<span class="muted">Used for invite emails and the test button below. Password is stored server-side and never returned.</span>
		</div>
		<span class="lamp {email.configured ? 'green' : 'grey'}">{email.configured ? 'configured' : 'not configured'}</span>
	</div>
	<div class="form-row">
		<div class="field">
			<label for="smtp-host">SMTP host</label>
			<input id="smtp-host" type="text" placeholder="smtp.example.com" bind:value={email.host} />
		</div>
		<div class="field" style="flex: 0 1 120px">
			<label for="smtp-port">Port</label>
			<input id="smtp-port" type="number" min="1" max="65535" bind:value={email.port} />
		</div>
		<div class="field" style="flex: 0 1 190px">
			<label for="smtp-enc">Encryption</label>
			<SelectMenu
				id="smtp-enc"
				value={email.encryption}
				options={[
					{ value: 'starttls', label: 'STARTTLS (587)' },
					{ value: 'ssl', label: 'Implicit TLS / SSL (465)' },
					{ value: 'none', label: 'None (plain, dev only)' }
				]}
				onchange={(v) => (email = { ...email, encryption: v })}
			/>
		</div>
	</div>
	<div class="form-row">
		<div class="field">
			<label for="smtp-from">From address</label>
			<input id="smtp-from" type="text" placeholder="PayloadFox <invites@example.com>" bind:value={email.from} />
		</div>
		<div class="field">
			<label for="smtp-user">Username (optional)</label>
			<input id="smtp-user" type="text" placeholder="apikey / user" bind:value={email.username} />
		</div>
		<div class="field">
			<label for="smtp-pass">Password</label>
			<input id="smtp-pass" type="password" placeholder={email.has_password ? '•••••••• (leave blank to keep)' : 'password'} bind:value={emailPassword} />
		</div>
	</div>
	{#if email.has_password}
		<label class="clear-pass"><input type="checkbox" bind:checked={clearPassword} /> Clear saved password</label>
	{/if}
	<div class="toolbar" style="margin-top: 8px">
		<button class="primary" on:click={saveEmail} disabled={savingEmail || !emailLoaded}>
			<Icon name="save" size={13} /> {savingEmail ? 'Saving…' : 'Save SMTP settings'}
		</button>
		<button on:click={testEmail} disabled={testingEmail || !email.configured}>
			<Icon name="play" size={13} /> {testingEmail ? 'Sending test…' : 'Send test email to me'}
		</button>
	</div>
	<p class="hint">Invites include an accept link valid for 7 days. If SMTP fails, the invite still exists and the link is shown for manual sharing.</p>
</div>

<style>
	.split {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 18px;
		margin-bottom: 18px;
	}
	.col {
		margin: 0;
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
	.panel-head-row {
		display: flex;
		justify-content: space-between;
		align-items: flex-start;
		gap: 12px;
		flex-wrap: wrap;
		margin-bottom: 10px;
	}
	.panel-head-row strong {
		display: block;
		font-family: var(--font-type);
		font-size: 12px;
		font-weight: 700;
		letter-spacing: 0.1em;
		text-transform: uppercase;
		color: var(--ink);
	}
	.panel-head-row .muted {
		font-size: 12px;
	}
	.invite-form {
		display: flex;
		gap: 10px;
		flex-wrap: wrap;
		align-items: flex-end;
		margin-top: 14px;
		padding-top: 14px;
		border-top: 1px dashed var(--line-strong);
	}
	.invite-form .field {
		flex: 1 1 220px;
		margin-bottom: 0;
	}
	.invite-result {
		margin-top: 12px;
		padding: 12px;
		border: 1px solid var(--amber);
		border-radius: var(--radius-lg);
		background: var(--amber-dim);
		animation: pf-rise 0.18s ease both;
	}
	.invite-result.sent {
		border-color: var(--green);
		background: var(--green-dim);
	}
	.ir-head {
		display: flex;
		align-items: center;
		gap: 10px;
		margin-bottom: 8px;
	}
	.ir-head strong {
		display: block;
		font-family: var(--font-display);
		font-size: 14px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.03em;
	}
	.ir-head .muted {
		font-size: 11.5px;
	}
	.link-line {
		display: flex;
		align-items: center;
		gap: 8px;
		flex-wrap: wrap;
	}
	.link-line code {
		flex: 1;
		min-width: 220px;
		font-size: 11.5px;
		word-break: break-all;
		background: var(--field);
		border: 1px solid var(--line-strong);
		padding: 7px 9px;
		border-radius: var(--radius);
	}
	.form-row {
		display: flex;
		gap: 10px;
		flex-wrap: wrap;
		margin-bottom: 10px;
	}
	.form-row .field {
		flex: 1 1 200px;
		margin-bottom: 0;
	}
	.clear-pass {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		font-family: var(--font-body);
		font-size: 12px;
		letter-spacing: 0;
		text-transform: none;
		color: var(--muted);
		margin: 0;
	}
	.clear-pass input {
		width: auto;
		accent-color: var(--red-bright);
	}
	.hint {
		color: var(--muted);
		font-size: 12.5px;
		margin: 6px 0 0;
		line-height: 1.45;
	}
	@media (max-width: 900px) {
		.split {
			grid-template-columns: 1fr;
		}
	}
</style>
