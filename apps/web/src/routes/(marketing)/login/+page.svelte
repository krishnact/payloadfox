<script>
	import { goto } from '$app/navigation';
	import { page } from '$app/stores';
	import { auth } from '$lib/api.js';
	import { makeT } from '$lib/i18n/index.js';

	let { data } = $props();
	let t = $derived(makeT(data.locale));

	let email = '';
	let password = '';
	let error = '';
	let busy = false;
	async function submit() {
		error = '';
		busy = true;
		try {
			await auth.login({ email, password });
			const next = $page.url.searchParams.get('next') || '/overview';
			goto(next);
		} catch (e) {
			error = e.message;
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head>
	<title>{t('login.title')} — PayloadFox</title>
	<meta name="robots" content="noindex" />
</svelte:head>

<section class="auth">
	<div class="auth-card panel">
		<span class="head-note card-note">{t('login.kicker')}</span>
		<h1>{t('login.title')}</h1>
		<p class="lead">{t('login.lead')}</p>
		<form on:submit|preventDefault={submit}>
			<div class="field">
				<label for="email">{t('login.email')}</label>
				<input id="email" type="email" bind:value={email} required autocomplete="email" />
			</div>
			<div class="field">
				<label for="password">{t('login.password')}</label>
				<input
					id="password"
					type="password"
					bind:value={password}
					required
					autocomplete="current-password"
				/>
			</div>
			{#if error}<p class="status-bad">{error}</p>{/if}
			<button type="submit" class="primary" disabled={busy} style="width: 100%">{busy ? t('login.busy') : t('login.submit')}</button>
		</form>
		<p class="switch">{t('login.switch')} <a href="/signup">{t('login.switch_link')}</a></p>
	</div>
</section>

<style>
	.auth {
		flex: 1;
		display: flex;
		align-items: center;
		justify-content: center;
		padding: 40px 20px;
	}
	.auth-card {
		width: 100%;
		max-width: 400px;
	}
	.switch {
		margin: 18px 0 0;
		font-size: 13px;
		color: var(--muted);
		text-align: center;
	}
</style>
