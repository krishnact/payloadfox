<script>
	import { goto } from '$app/navigation';
	import { auth } from '$lib/api.js';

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

<section class="auth">
	<div class="auth-card panel">
		<div class="kicker">New board</div>
		<h1>Create your account</h1>
		<p class="lead">
			One signup sets up your organization, a default project, and a production environment —
			ready to take your first event.
		</p>

		<form on:submit|preventDefault={submit}>
			<div class="row">
				<div class="field">
					<label for="name">Your name</label>
					<input id="name" type="text" bind:value={name} required autocomplete="name" />
				</div>
				<div class="field">
					<label for="org">Organization name</label>
					<input id="org" type="text" bind:value={orgName} required placeholder="Acme Inc" />
				</div>
			</div>
			<div class="field">
				<label for="email">Work email</label>
				<input id="email" type="email" bind:value={email} required autocomplete="email" />
			</div>
			<div class="field">
				<label for="password">Password</label>
				<input
					id="password"
					type="password"
					bind:value={password}
					required
					minlength="8"
					autocomplete="new-password"
				/>
				<div class="hint">At least 8 characters.</div>
			</div>
			{#if error}<p class="status-bad">{error}</p>{/if}
			<button type="submit" disabled={busy} style="width: 100%"
				>{busy ? 'Creating…' : 'Create account'}</button
			>
		</form>

		<p class="switch">Already have a board? <a href="/login">Log in →</a></p>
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
	.switch {
		margin: 18px 0 0;
		font-size: 13px;
		color: var(--muted);
		text-align: center;
	}
</style>
