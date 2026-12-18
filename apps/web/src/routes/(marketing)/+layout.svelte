<script>
	import { page } from '$app/stores';
	import { invalidateAll } from '$app/navigation';
	import { makeT, locales } from '$lib/i18n/index.js';
	import ThemeToggle from '$lib/components/ThemeToggle.svelte';

	let { data, children } = $props();
	let t = $derived(makeT(data.locale));

	// Cookie + full reload of loads: pickLocale (server hook) re-resolves
	// locale from pf_locale, re-rendering <html lang> and all copy.
	function setLocale(next) {
		document.cookie = `pf_locale=${next}; path=/; max-age=31536000; samesite=lax`;
		invalidateAll();
	}
</script>

<div class="sheet">
	<header class="margin-top">
		<a href="/" class="brand">
			<span class="brand-mark" aria-hidden="true"></span>
			PayloadFox
		</a>
		<nav>
			<ThemeToggle compact />
			<span class="lang" role="group" aria-label={t('nav.language')}>
				{#each locales as code}
					<button
						class="lang-btn"
						class:active={code === data.locale}
						disabled={code === data.locale}
						on:click={() => setLocale(code)}>{code.toUpperCase()}</button
					>
				{/each}
			</span>
			<a class="nav-link nav-wide" href="/pricing" class:active={$page.url.pathname === '/pricing'}
				>{t('nav.pricing')}</a
			>
			<a class="nav-link nav-wide" href="/docs" class:active={$page.url.pathname.startsWith('/docs')}
				>{t('nav.docs')}</a
			>
			{#if $page.url.pathname !== '/login'}<a class="nav-link" href="/login">{t('nav.login')}</a>{/if}
			{#if $page.url.pathname !== '/signup'}<a class="btn primary small" href="/signup">{t('nav.get_started')}</a>{/if}
		</nav>
	</header>
	{@render children()}
	<footer class="margin-foot">
		<span>{t('footer.tagline')}</span>
		<span class="foot-links">
			<a href="/pricing">{t('nav.pricing')}</a>
			<a href="/docs">{t('nav.docs')}</a>
		</span>
		<span class="type">© {new Date().getFullYear()} · EXCHANGE 7742</span>
	</footer>
</div>

<style>
	.sheet {
		min-height: 100vh;
		display: flex;
		flex-direction: column;
		/* the print margin of the drawing sheet */
		border: 1px solid var(--line-strong);
		margin: 10px;
		background: var(--paper-0);
	}
	.margin-top {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 16px;
		padding: 16px clamp(20px, 5vw, 56px);
		border-bottom: 2px solid var(--ink);
	}
	.brand {
		display: inline-flex;
		align-items: center;
		gap: 10px;
		font-family: var(--font-display);
		font-weight: 600;
		font-size: 19px;
		text-transform: uppercase;
		letter-spacing: 0.06em;
		color: var(--ink);
	}
	.brand:hover {
		text-decoration: none;
	}
	.brand-mark {
		width: 13px;
		height: 13px;
		border-radius: 50%;
		border: 2px solid var(--ink);
		background: var(--red-bright);
	}
	.margin-top nav {
		display: flex;
		align-items: center;
		gap: 16px;
	}
	.nav-link {
		font-family: var(--font-type);
		font-size: 12px;
		font-weight: 700;
		letter-spacing: 0.08em;
		text-transform: uppercase;
		color: var(--ink-dim);
	}
	.nav-link:hover {
		color: var(--red);
	}
	.nav-link.active {
		color: var(--red);
		text-decoration: underline;
		text-underline-offset: 4px;
	}
	.foot-links {
		display: inline-flex;
		gap: 14px;
	}
	.foot-links a {
		color: var(--muted);
	}
	.foot-links a:hover {
		color: var(--red);
	}
	.lang {
		display: inline-flex;
		gap: 2px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		padding: 2px;
		background: var(--paper-1);
	}
	.lang-btn {
		font-family: var(--font-type);
		font-size: 11px;
		font-weight: 700;
		letter-spacing: 0.06em;
		padding: 3px 8px;
		border: none;
		border-radius: var(--radius);
		background: transparent;
		color: var(--muted);
		cursor: pointer;
	}
	.lang-btn:disabled {
		cursor: default;
	}
	.lang-btn.active {
		background: var(--ink);
		color: var(--paper-1);
	}
	.margin-foot {
		margin-top: auto;
		padding: 20px clamp(20px, 5vw, 56px);
		border-top: 2px solid var(--ink);
		display: flex;
		justify-content: space-between;
		gap: 12px;
		flex-wrap: wrap;
		color: var(--muted);
		font-size: 12.5px;
	}
	.type {
		font-family: var(--font-type);
		font-size: 11px;
		letter-spacing: 0.1em;
	}
	@media (max-width: 640px) {
		.margin-top {
			padding: 12px 14px;
			gap: 8px;
		}
		.nav-link {
			font-size: 10.5px;
			padding: 7px 8px;
			border: 1.5px solid var(--ink);
			border-radius: var(--radius);
			background: var(--paper-1);
			color: var(--ink);
		}
		.brand {
			font-size: 16px;
			gap: 7px;
		}
		.margin-top nav {
			gap: 6px;
		}
		.brand {
			font-size: 16px;
			gap: 7px;
		}
		.margin-top nav :global(.btn.primary.small) {
			display: none;
		}
		.nav-wide {
			display: none;
		}
		.margin-foot {
			padding: 16px 14px;
		}
	}
</style>
