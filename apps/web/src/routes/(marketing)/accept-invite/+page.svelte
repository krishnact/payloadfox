<script>
	import { goto } from '$app/navigation';
	import { page } from '$app/stores';
	import { auth } from '$lib/api.js';
	import { makeT } from '$lib/i18n/index.js';

	let { data } = $props();
	let t = $derived(makeT(data.locale));

	let token = $page.url.searchParams.get('token') || '';
	let name = '';
	let password = '';
	let error = '';
	let busy = false;
	async function submit() {
		error = '';
		busy = true;
		try {
			await auth.acceptInvite({ token, name, password });
			goto('/overview');
		} catch (e) {
			error = e.message;
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head>
	<title>{t('accept_invite.title')} — PayloadFox</title>
	<meta name="robots" content="noindex" />
</svelte:head>

<section class="auth">
	<div class="auth-card panel">
		<span class="head-note card-note">{t('accept_invite.kicker')}</span>
		<h1>{t('accept_invite.title')}</h1>
		<p class="lead">{t('accept_invite.lead')}</p>
		<form on:submit|preventDefault={submit}>
			<div class="field">
				<label for="token">{t('accept_invite.token')}</label>
				<input id="token" type="text" class="mono" bind:value={token} required />
			</div>
			<div class="field">
				<label for="name">{t('accept_invite.name')}</label>
				<input id="name" type="text" bind:value={name} autocomplete="name" />
			</div>
			<div class="field">
				<label for="password">{t('accept_invite.password')}</label>
				<input id="password" type="password" bind:value={password} minlength="8" autocomplete="new-password" />
			</div>
			{#if error}<p class="status-bad">{error}</p>{/if}
			<button type="submit" class="primary" disabled={busy} style="width: 100%">{busy ? t('accept_invite.busy') : t('accept_invite.submit')}</button>
		</form>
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
		max-width: 420px;
	}
</style>
