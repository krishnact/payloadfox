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
	import Icon from '$lib/components/Icon.svelte';
	import ThemeToggle from '$lib/components/ThemeToggle.svelte';
	import SelectMenu from '$lib/components/SelectMenu.svelte';

	let checked = false;
	let switching = false;
	let mobileMenu = false;

	// the sheet number printed in the top margin strip of the deck
	$: pageSection = (() => {
		const p = $page.url.pathname;
		if (p === '/overview') return 'Sheet 01 · Overview';
		if (p === '/sources') return 'Sheet 02 · Sources';
		if (p === '/destinations') return 'Sheet 03 · Destinations';
		if (p === '/routes') return 'Sheet 04 · Routes';
		if (p.startsWith('/workflows')) return 'Sheet 05 · Workflows';
		if (p === '/events') return 'Sheet 06 · Events & deliveries';
		if (p === '/tunnels') return 'Sheet 07 · Tunnel agents';
		if (p === '/api-keys') return 'Sheet 08 · API keys';
		if (p === '/billing') return 'Sheet 09 · Billing & usage';
		if (p === '/settings') return 'Sheet 10 · Settings';
		return 'PayloadFox';
	})();
	$: activeEnvName = $environments.find((e) => e.ID === $activeEnvironmentId)?.Name ?? '—';

	const nav = [
		{ section: 'Signal', items: [{ href: '/overview', label: 'Overview', icon: 'overview' }] },
		{
			section: 'Inventory',
			items: [
				{ href: '/sources', label: 'Sources', icon: 'source' },
				{ href: '/destinations', label: 'Destinations', icon: 'destination' },
				{ href: '/routes', label: 'Routes', icon: 'route' },
				{ href: '/workflows', label: 'Workflows', icon: 'workflow' }
			]
		},
		{
			section: 'Operate',
			items: [
				{ href: '/events', label: 'Events & deliveries', icon: 'events' },
				{ href: '/tunnels', label: 'Tunnel agents', icon: 'tunnel' }
			]
		},
		{
			section: 'Account',
			items: [
				{ href: '/api-keys', label: 'API keys', icon: 'key' },
				{ href: '/billing', label: 'Billing & usage', icon: 'billing' },
				{ href: '/settings', label: 'Settings', icon: 'settings' }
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

	async function onSwitchOrg(id) {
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
			<div class="rail-top">
				<a href="/overview" class="rail-brand">
					<span class="brand-mark" aria-hidden="true"></span>
					PayloadFox
				</a>
				<button
					type="button"
					class="rail-toggle ghost small"
					aria-expanded={mobileMenu}
					on:click={() => (mobileMenu = !mobileMenu)}
				>
					<Icon name={mobileMenu ? 'close' : 'overview'} size={13} /> {mobileMenu ? 'Close' : 'Menu'}
				</button>
			</div>

			<div class="rail-body" class:open={mobileMenu}>
			<div class="rail-switcher">
				<label for="org-switch">Organization</label>
				{#if $organizations.length > 1}
					<SelectMenu
						id="org-switch"
						value={$activeOrgId}
						options={$organizations.map((o) => ({ value: o.ID, label: o.Name }))}
						onchange={onSwitchOrg}
						disabled={switching}
					/>
				{:else}
					<div class="static-value">{$organizations[0]?.Name ?? '—'}</div>
				{/if}
			</div>

			<div class="rail-switcher">
				<label for="env-switch">Environment</label>
				{#if $environments.length}
					<SelectMenu
						id="env-switch"
						value={$activeEnvironmentId}
						options={$environments.map((env) => ({ value: env.ID, label: `${env.ProjectName} / ${env.Name}` }))}
						onchange={(v) => setActiveEnvironment(v)}
					/>
				{:else}
					<div class="static-value muted">no environments yet</div>
				{/if}
			</div>

			<nav class="rail-nav">
				{#each nav as group}
					<div class="rail-group">
						<h3>{group.section}</h3>
						{#each group.items as item}
							<a href={item.href} on:click={() => (mobileMenu = false)} class:active={$page.url.pathname === item.href || ($page.url.pathname.startsWith(item.href + '/'))}>
								<Icon name={item.icon} size={15} />
								<span>{item.label}</span>
							</a>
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
			</div>
		</aside>
		<div class="deck-wrap">
			<header class="deck-strip">
				<span>{pageSection}</span>
				<div class="strip-right">
					<ThemeToggle compact />
					<span class="env-tag">● {activeEnvName}</span>
				</div>
			</header>
			<main class="deck">
				<slot />
			</main>
		</div>
	</div>
{/if}

<style>
	.shell {
		display: grid;
		grid-template-columns: 248px 1fr;
		min-height: 100vh;
	}
	.rail {
		background: var(--paper-1);
		border-right: 2px solid var(--ink);
		display: flex;
		flex-direction: column;
		padding: 18px 16px;
		gap: 18px;
	}
	.rail-top {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
	}
	.rail-toggle {
		display: none;
		align-items: center;
		gap: 5px;
		white-space: nowrap;
	}
	.rail-body {
		display: flex;
		flex-direction: column;
		gap: 18px;
		flex: 1;
		min-height: 0;
	}
	.rail-brand {
		display: inline-flex;
		align-items: center;
		gap: 9px;
		font-family: var(--font-display);
		font-weight: 600;
		font-size: 17px;
		text-transform: uppercase;
		letter-spacing: 0.05em;
		color: var(--ink);
	}
	.rail-brand:hover {
		text-decoration: none;
	}
	.brand-mark {
		width: 12px;
		height: 12px;
		border-radius: 50%;
		border: 2px solid var(--ink);
		background: var(--red-bright);
		flex-shrink: 0;
	}
	.rail-switcher label {
		margin-bottom: 4px;
	}
	.rail-switcher :global(.sm-trigger) {
		font-size: 12px;
		padding: 7px 9px;
	}
	.static-value {
		font-size: 13px;
		color: var(--ink-dim);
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
		display: flex;
		align-items: center;
		gap: 9px;
		padding: 7px 10px;
		border-radius: var(--radius);
		font-size: 13.5px;
		color: var(--ink-dim);
		transition: background 0.14s, color 0.14s, transform 0.14s;
	}
	.rail-group a:hover {
		background: var(--paper-2);
		color: var(--ink);
		text-decoration: none;
		transform: translateX(2px);
	}
	/* active line: the selected trunk — ink plate, red mark */
	.rail-group a.active {
		background: var(--ink);
		color: var(--paper-1);
		box-shadow: inset 3px 0 0 var(--red-bright);
	}
	.rail-group a.active :global(.icon) {
		color: var(--red-bright);
	}
	.rail-foot {
		border-top: 2px solid var(--ink);
		padding-top: 12px;
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 10px;
	}
	.who {
		min-width: 0;
		flex: 1;
	}
	.who .name {
		font-size: 13px;
		color: var(--ink-dim);
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.who .email {
		font-size: 11px;
		color: var(--muted);
		display: block;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.rail-foot :global(button) {
		white-space: nowrap;
		flex-shrink: 0;
	}
	.deck-wrap {
		display: flex;
		flex-direction: column;
		min-width: 0;
	}
	.deck-strip {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		padding: 9px clamp(20px, 3vw, 44px);
		border-bottom: 1.5px solid var(--ink);
		background: var(--paper-2);
		font-family: var(--font-type);
		font-size: 11px;
		font-weight: 700;
		letter-spacing: 0.14em;
		text-transform: uppercase;
		color: var(--ink-dim);
		position: sticky;
		top: 0;
		z-index: 20;
	}
	.strip-right {
		display: flex;
		align-items: center;
		gap: 10px;
		flex-shrink: 0;
	}
	.deck-strip .env-tag {
		color: var(--red);
		white-space: nowrap;
	}
	.deck {
		padding: 28px clamp(20px, 3vw, 44px);
		width: 100%;
		min-width: 0;
	}
	@media (max-width: 860px) {
		.shell {
			grid-template-columns: 1fr;
		}
		.rail {
			border-right: none;
			border-bottom: 2px solid var(--ink);
			padding: 12px 14px;
			gap: 10px;
		}
		.rail-toggle {
			display: inline-flex;
		}
		.rail-body {
			display: none;
		}
		.rail-body.open {
			display: flex;
			gap: 12px;
			padding-top: 4px;
		}
		.rail-nav {
			flex: initial;
			overflow: visible;
		}
		.rail-foot {
			margin-top: 4px;
		}
	}
</style>
