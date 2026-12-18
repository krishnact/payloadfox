<script>
	import { goto } from '$app/navigation';
	import { auth } from '$lib/api.js';
	import { makeT } from '$lib/i18n/index.js';

	let { data } = $props();
	let t = $derived(makeT(data.locale));

	let name = '';
	let email = '';
	let password = '';
	let orgName = '';
	let error = '';
	let busy = false;
	async function submit() {
		error = '';
		busy = true;
		try {
			await auth.signup({ name, email, password, org_name: orgName });
			goto('/overview');
		} catch (e) {
			error = e.message;
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head>
	<title>{t('signup.title')} — PayloadFox</title>
	<meta name="description" content={t('signup.lead')} />
</svelte:head>

<section class="auth">
	<div class="auth-card panel">
		<span class="head-note card-note">{t('signup.kicker')}</span>
		<h1>{t('signup.title')}</h1>
		<p class="lead">
			{t('signup.lead')}
		</p>
		<form on:submit|preventDefault={submit}>
			<div class="row">
				<div class="field">
					<label for="name">{t('signup.name')}</label>
					<input id="name" type="text" bind:value={name} required autocomplete="name" />
				</div>
				<div class="field">
					<label for="org">{t('signup.org')}</label>
					<input id="org" type="text" bind:value={orgName} required placeholder="Acme Inc" />
				</div>
			</div>
			<div class="field">
				<label for="email">{t('signup.email')}</label>
				<input id="email" type="email" bind:value={email} required autocomplete="email" />
			</div>
			<div class="field">
				<label for="password">{t('signup.password')}</label>
				<input
					id="password"
					type="password"
					bind:value={password}
					required
					minlength="8"
					autocomplete="new-password"
				/>
				<div class="hint">{t('signup.password_hint')}</div>
			</div>
			{#if error}<p class="status-bad">{error}</p>{/if}
			<button type="submit" class="primary" disabled={busy} style="width: 100%"
				>{busy ? t('signup.busy') : t('signup.submit')}</button
			>
		</form>
		<p class="switch">{t('signup.switch')} <a href="/login">{t('signup.switch_link')}</a></p>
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
		max-width: 460px;
	}
	.hint {
		font-size: 11px;
		color: var(--muted);
		margin-top: 4px;
	}
	.row {
		margin-bottom: 14px;
	}
	.switch {
		margin: 18px 0 0;
		font-size: 13px;
		color: var(--muted);
		text-align: center;
	}
</style>
