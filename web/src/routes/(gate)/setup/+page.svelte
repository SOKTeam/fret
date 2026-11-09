<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api, ApiError, type AuthState } from '#lib/api.ts';
	import { setAuthState } from '#lib/auth.ts';
	import { errorMessage } from '#lib/errors.ts';
	import { t } from '#lib/i18n/index.svelte.ts';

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
			error = err instanceof ApiError ? errorMessage(err) : t('setup.failed');
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>{t('setup.title')} · Fret</title></svelte:head>

<form onsubmit={submit}>
	<div class="head"><span>{t('setup.title')}</span><span>N° 0001</span></div>
	<h1 class="stencil">{t('setup.heading1')}<br />{t('setup.heading2')}</h1>
	<span class="stamp">{t('setup.stamp')}</span>
	<p class="lead">{t('setup.lead')}</p>

	<div class="field">
		<label for="password">{t('common.password')}</label>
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
		<span class="hint" id="password-hint">{t('setup.min', { n: MIN })}</span>
	</div>

	<div class="field">
		<label for="confirm">{t('setup.confirm')}</label>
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
		{#if mismatch}<span class="hint" id="confirm-error">{t('setup.mismatch')}</span>{/if}
	</div>

	{#if error}<p class="alert" role="alert">{error}</p>{/if}

	<button class="btn btn-primary btn-big" type="submit" disabled={busy || !ready}>
		{busy ? t('setup.opening') : t('setup.submit')}
	</button>
</form>
