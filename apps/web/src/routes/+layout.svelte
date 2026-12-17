<script>
	import '../app.css';
</script>

<svelte:head>
	<!-- self-hosted variable fonts: one file per family covers all weights -->
	<link rel="preload" href="/fonts/archivo-latin.woff2" as="font" type="font/woff2" crossorigin />
	<link rel="preload" href="/fonts/oxanium-latin.woff2" as="font" type="font/woff2" crossorigin />
	<link rel="preload" href="/fonts/jetbrains-mono-latin.woff2" as="font" type="font/woff2" crossorigin />
</svelte:head>

<slot />
