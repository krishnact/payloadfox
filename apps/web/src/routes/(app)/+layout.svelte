<script>
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/stores';
	import { auth } from '$lib/api.js';
	import {
		user,
		organizations,
		activeOrgId,
		environments,
		activeEnvironmentId,
		restoreActiveEnvironment,
		setActiveEnvironment,
		pickDefaultEnvironment,
		clearSession
	} from '$lib/session.js';
	import { orgs } from '$lib/api.js';

	let checked = false;
	let switching = false;

	const nav = [
		{ section: 'Signal', items: [{ href: '/overview', label: 'Overview' }] },
		{
			section: 'Inventory',
			items: [
				{ href: '/sources', label: 'Sources' },
				{ href: '/destinations', label: 'Destinations' },
				{ href: '/routes', label: 'Routes' },
				{ href: '/workflows', label: 'Workflows' }
			]
		},
		{
			section: 'Operate',
			items: [
				{ href: '/events', label: 'Events & deliveries' },
				{ href: '/tunnels', label: 'Tunnel agents' }
			]
		},
		{
			section: 'Account',
			items: [
				{ href: '/api-keys', label: 'API keys' },
				{ href: '/billing', label: 'Billing & usage' },
				{ href: '/settings', label: 'Settings' }
			]
		}
	];

	onMount(async () => {
		restoreActiveEnvironment();
		try {
			const me = await auth.me();
			user.set(me.user);
			organizations.set(me.organizations ?? []);
			activeOrgId.set(me.active_organization ?? '');
			const envs = await orgs.listEnvironments();
			environments.set(envs.data ?? []);
			pickDefaultEnvironment(envs.data ?? []);
			checked = true;
		} catch {
			clearSession();
			goto(`/login?next=${encodeURIComponent($page.url.pathname)}`);
		}
	});

	async function doLogout() {
		await auth.logout().catch(() => {});
		clearSession();
		goto('/login');
	}

	async function onSwitchOrg(e) {
		const id = e.target.value;
		switching = true;
		try {
			await auth.switchOrg(id);
			const me = await auth.me();
			user.set(me.user);
			organizations.set(me.organizations ?? []);
			activeOrgId.set(me.active_organization ?? '');
			const envs = await orgs.listEnvironments();
			environments.set(envs.data ?? []);
			setActiveEnvironment('');
			pickDefaultEnvironment(envs.data ?? []);
		} finally {
			switching = false;
		}
	}
</script>

{#if checked}
	<div class="shell">
		<aside class="rail">
			<a href="/overview" class="rail-brand">
				<span class="brand-mark" aria-hidden="true"></span>
				PayloadFox
			</a>

			<div class="rail-switcher">
				<label for="org-switch">Organization</label>
				{#if $organizations.length > 1}
					<select id="org-switch" value={$activeOrgId} on:change={onSwitchOrg} disabled={switching}>
						{#each $organizations as o}
							<option value={o.ID}>{o.Name}</option>
						{/each}
					</select>
				{:else}
					<div class="static-value">{$organizations[0]?.Name ?? '—'}</div>
				{/if}
			</div>

			<div class="rail-switcher">
				<label for="env-switch">Environment</label>
				{#if $environments.length}
					<select
						id="env-switch"
						value={$activeEnvironmentId}
						on:change={(e) => setActiveEnvironment(e.target.value)}
					>
						{#each $environments as env}
							<option value={env.ID}>{env.ProjectName} / {env.Name}</option>
						{/each}
					</select>
				{:else}
					<div class="static-value muted">no environments yet</div>
				{/if}
			</div>

			<nav class="rail-nav">
				{#each nav as group}
					<div class="rail-group">
						<h3>{group.section}</h3>
						{#each group.items as item}
							<a href={item.href} class:active={$page.url.pathname === item.href}>{item.label}</a>
						{/each}
					</div>
				{/each}
			</nav>

			<div class="rail-foot">
				<div class="who">
					<div class="name">{$user?.name ?? ''}</div>
					<div class="email mono">{$user?.email ?? ''}</div>
				</div>
				<button class="ghost small" on:click={doLogout}>Log out</button>
			</div>
		</aside>
		<main class="deck">
			<slot />
		</main>
	</div>
{/if}

<style>
	.shell {
		display: grid;
		grid-template-columns: 248px 1fr;
		min-height: 100vh;
	}
	.rail {
		background: linear-gradient(180deg, var(--iron-1), var(--iron-0));
		border-right: 1px solid var(--line);
		display: flex;
		flex-direction: column;
		padding: 18px 16px;
		gap: 18px;
	}
	.rail-brand {
		display: inline-flex;
		align-items: center;
		gap: 9px;
		font-family: var(--font-display);
		font-weight: 800;
		font-size: 16px;
		color: var(--ivory);
	}
	.rail-brand:hover {
		text-decoration: none;
	}
	.brand-mark {
		width: 11px;
		height: 11px;
		border-radius: 50%;
		background: radial-gradient(circle at 35% 30%, var(--signal-amber), var(--signal-red) 70%);
		box-shadow: 0 0 8px var(--signal-amber);
		flex-shrink: 0;
	}
	.rail-switcher label {
		margin-bottom: 4px;
	}
	.rail-switcher select {
		font-size: 12.5px;
		padding: 7px 9px;
	}
	.static-value {
		font-size: 13px;
		color: var(--ivory-dim);
		padding: 7px 0 2px;
	}
	.static-value.muted {
		color: var(--muted);
	}
	.rail-nav {
		flex: 1;
		overflow-y: auto;
		display: flex;
		flex-direction: column;
		gap: 16px;
	}
	.rail-group h3 {
		font-size: 10px;
		margin-bottom: 6px;
		padding-left: 10px;
	}
	.rail-group a {
		display: block;
		padding: 7px 10px;
		border-radius: var(--radius);
		font-size: 13.5px;
		color: var(--ivory-dim);
		border-left: 2px solid transparent;
	}
	.rail-group a:hover {
		background: var(--iron-2);
		color: var(--ivory);
		text-decoration: none;
	}
	.rail-group a.active {
		background: var(--iron-2);
		border-left-color: var(--brass);
		color: var(--brass-bright);
	}
	.rail-foot {
		border-top: 1px solid var(--line);
		padding-top: 12px;
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
	}
	.who .name {
		font-size: 13px;
		color: var(--ivory-dim);
	}
	.who .email {
		font-size: 11px;
		color: var(--muted);
	}
	.deck {
		padding: 28px clamp(20px, 3vw, 44px);
		max-width: 1080px;
		width: 100%;
	}
	@media (max-width: 860px) {
		.shell {
			grid-template-columns: 1fr;
		}
		.rail {
			border-right: none;
			border-bottom: 1px solid var(--line);
		}
	}
</style>
