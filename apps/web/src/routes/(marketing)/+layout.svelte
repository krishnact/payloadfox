<script>
	import { page } from '$app/stores';
	import { invalidateAll } from '$app/navigation';
	import { makeT, locales } from '$lib/i18n/index.js';

	let { data, children } = $props();
	let t = $derived(makeT(data.locale));

	// Cookie + full reload of loads: pickLocale (server hook) re-resolves
	// locale from pf_locale, re-rendering <html lang> and all copy.
	function setLocale(next) {
		document.cookie = `pf_locale=${next}; path=/; max-age=31536000; samesite=lax`;
		invalidateAll();
	}
</script>

<div class="marketing">
	<header class="m-top">
		<a href="/" class="brand">
			<span class="brand-mark" aria-hidden="true"></span>
			PayloadFox
		</a>
		<nav>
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
			{#if $page.url.pathname !== '/login'}<a href="/login">{t('nav.login')}</a>{/if}
			{#if $page.url.pathname !== '/signup'}<a class="btn small" href="/signup">{t('nav.get_started')}</a>{/if}
		</nav>
	</header>
	{@render children()}
	<footer class="m-foot">
		<span>{t('footer.tagline')}</span>
		<span class="mono">© {new Date().getFullYear()}</span>
	</footer>
</div>

<style>
	.marketing {
		min-height: 100vh;
		display: flex;
		flex-direction: column;
	}
	.m-top {
		display: flex;
		align-items: center;
		justify-content: space-between;
		padding: 20px clamp(20px, 5vw, 64px);
		border-bottom: 1px solid var(--line);
	}
	.brand {
		display: inline-flex;
		align-items: center;
		gap: 10px;
		font-family: var(--font-display);
		font-weight: 800;
		font-size: 18px;
		color: var(--ivory);
		letter-spacing: 0.01em;
	}
	.brand:hover {
		text-decoration: none;
	}
	.brand-mark {
		width: 14px;
		height: 14px;
		border-radius: 50%;
		background: radial-gradient(circle at 35% 30%, var(--signal-amber), var(--signal-red) 70%);
		box-shadow: 0 0 10px var(--signal-amber);
	}
	.m-top nav {
		display: flex;
		align-items: center;
		gap: 18px;
	}
	.m-top nav a:not(.btn) {
		color: var(--muted);
	}
	.m-top nav a:not(.btn):hover {
		color: var(--brass-bright);
	}
	.lang {
		display: inline-flex;
		gap: 2px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		padding: 2px;
		margin-right: 6px;
	}
	.lang-btn {
		font: inherit;
		font-size: 11px;
		font-weight: 700;
		letter-spacing: 0.04em;
		padding: 4px 8px;
		border: none;
		border-radius: calc(var(--radius) - 3px);
		background: transparent;
		color: var(--muted);
		cursor: pointer;
	}
	.lang-btn:disabled {
		cursor: default;
	}
	.lang-btn.active {
		background: var(--iron-2);
		color: var(--brass-bright);
	}
	.m-foot {
		margin-top: auto;
		padding: 24px clamp(20px, 5vw, 64px);
		border-top: 1px solid var(--line);
		display: flex;
		justify-content: space-between;
		color: var(--muted);
		font-size: 12px;
	}
</style>
