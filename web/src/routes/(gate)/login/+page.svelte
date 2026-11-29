<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api, ApiError, type AuthState } from '#lib/api.ts';
	import { setAuthState } from '#lib/auth.ts';
	import { errorMessage } from '#lib/errors.ts';
	import { t } from '#lib/i18n/index.svelte.ts';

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
			error = err instanceof ApiError ? errorMessage(err) : t('login.failed');
			password = '';
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>{t('login.title')} · Fret</title></svelte:head>

<form onsubmit={submit}>
	<div class="head"><span>{t('login.badge')}</span><span>{t('login.badge2')}</span></div>
	<h1 class="display">{t('login.heading1')}<br />{t('login.heading2')}</h1>
	<span class="stamp">{t('login.stamp')}</span>
	<p class="lead">{t('login.lead')}</p>

	<div class="field">
		<label for="password">{t('common.password')}</label>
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
		{busy ? t('common.checking') : t('login.submit')}
	</button>
</form>
