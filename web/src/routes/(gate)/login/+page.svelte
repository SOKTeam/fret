<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api, ApiError, type AuthState } from '#lib/api.ts';
	import { setAuthState } from '#lib/auth.ts';

	let password = $state('');
	let error = $state('');
	let busy = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			setAuthState(await api.post<AuthState>('/auth/login', { password }));
			await goto(resolve('/(app)'), { replaceState: true });
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Connexion impossible.';
			password = '';
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Connexion · Fret</title></svelte:head>

<form onsubmit={submit}>
	<div class="head"><span>Badge d'accès</span><span>Sur présentation</span></div>
	<h1 class="stencil">Entrer<br />au quai</h1>
	<span class="stamp">Contrôle</span>
	<p class="lead">Présente ton mot de passe pour accéder aux envois.</p>

	<div class="field">
		<label for="password">Mot de passe</label>
		<!-- svelte-ignore a11y_autofocus -->
		<input
			id="password"
			class="input"
			type="password"
			autocomplete="current-password"
			required
			autofocus
			bind:value={password}
			aria-invalid={error ? 'true' : undefined}
			aria-describedby={error ? 'login-error' : undefined}
		/>
	</div>

	{#if error}<p class="alert" id="login-error" role="alert">{error}</p>{/if}

	<button class="btn btn-primary btn-big" type="submit" disabled={busy || !password}>
		{busy ? 'Vérification…' : 'Entrer au quai'}
	</button>
</form>
