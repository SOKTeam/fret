<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api, ApiError, type AuthState } from '#lib/api.ts';
	import { setAuthState } from '#lib/auth.ts';

	const MIN = 8;

	let password = $state('');
	let confirm = $state('');
	let error = $state('');
	let busy = $state(false);

	const tooShort = $derived(password.length > 0 && [...password].length < MIN);
	const mismatch = $derived(confirm.length > 0 && confirm !== password);
	const ready = $derived([...password].length >= MIN && confirm === password);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (!ready) return;
		busy = true;
		error = '';
		try {
			setAuthState(await api.post<AuthState>('/auth/setup', { password }));
			await goto(resolve('/(app)'), { replaceState: true });
		} catch (err) {
			error = err instanceof ApiError ? err.message : "Impossible d'ouvrir le quai.";
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Premier lancement · Fret</title></svelte:head>

<form onsubmit={submit}>
	<div class="head"><span>Premier lancement</span><span>N° 0001</span></div>
	<h1 class="stencil">Ouvrir<br />le quai</h1>
	<span class="stamp">Nouveau</span>
	<p class="lead">
		Choisis le mot de passe qui protégera Fret. Il te sera demandé à chaque nouvel appareil.
	</p>

	<div class="field">
		<label for="password">Mot de passe</label>
		<!-- svelte-ignore a11y_autofocus -->
		<input
			id="password"
			class="input"
			type="password"
			autocomplete="new-password"
			required
			autofocus
			bind:value={password}
			aria-invalid={tooShort ? 'true' : undefined}
			aria-describedby="password-hint"
		/>
		<span class="hint" id="password-hint">Au moins {MIN} caractères.</span>
	</div>

	<div class="field">
		<label for="confirm">Confirmation</label>
		<input
			id="confirm"
			class="input"
			type="password"
			autocomplete="new-password"
			required
			bind:value={confirm}
			aria-invalid={mismatch ? 'true' : undefined}
			aria-describedby={mismatch ? 'confirm-error' : undefined}
		/>
		{#if mismatch}<span class="hint" id="confirm-error">Les deux mots de passe diffèrent.</span
			>{/if}
	</div>

	{#if error}<p class="alert" role="alert">{error}</p>{/if}

	<button class="btn btn-primary btn-big" type="submit" disabled={busy || !ready}>
		{busy ? 'Ouverture…' : 'Ouvrir le quai'}
	</button>
</form>
