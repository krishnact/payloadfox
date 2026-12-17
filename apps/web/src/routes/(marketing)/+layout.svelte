<script>
	import { page } from '$app/stores';
</script>

<div class="marketing">
	<header class="m-top">
		<a href="/" class="brand">
			<span class="brand-mark" aria-hidden="true"></span>
			PayloadFox
		</a>
		<nav>
			{#if $page.url.pathname !== '/login'}<a href="/login">Log in</a>{/if}
			{#if $page.url.pathname !== '/signup'}<a class="btn small" href="/signup">Get started</a>{/if}
		</nav>
	</header>
	<slot />
	<footer class="m-foot">
		<span>PayloadFox — connect everything, route anywhere.</span>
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
