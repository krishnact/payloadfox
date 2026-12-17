<script>
	import { goto } from '$app/navigation';
	import { page } from '$app/stores';
	import { auth } from '$lib/api.js';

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

<section class="auth">
	<div class="auth-card panel">
		<div class="kicker">Signal clear</div>
		<h1>Log in</h1>
		<p class="lead">Route events into the board.</p>

		<form on:submit|preventDefault={submit}>
			<div class="field">
				<label for="email">Email</label>
				<input id="email" type="email" bind:value={email} required autocomplete="email" />
			</div>
			<div class="field">
				<label for="password">Password</label>
				<input
					id="password"
					type="password"
					bind:value={password}
					required
					autocomplete="current-password"
				/>
			</div>
			{#if error}<p class="status-bad">{error}</p>{/if}
			<button type="submit" disabled={busy} style="width: 100%">{busy ? 'Signing in…' : 'Log in'}</button>
		</form>

		<p class="switch">No account yet? <a href="/signup">Start a new board →</a></p>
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
