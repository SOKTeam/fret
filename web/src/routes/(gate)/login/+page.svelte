<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api, ApiError, type AuthState } from '#lib/api.ts';
	import { setAuthState } from '#lib/auth.ts';
	import { errorMessage } from '#lib/errors.ts';
	import { t } from '#lib/i18n/index.svelte.ts';
	import ScreenTitle from '#lib/components/ScreenTitle.svelte';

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

<ScreenTitle
	kicker="Fret · {location.hostname}"
	title="{t('login.heading1')} {t('login.heading2')}"
	muted="."
	subtitle={t('login.lead')}
/>

<form onsubmit={submit}>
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

	<button class="btn btn-primary" type="submit" disabled={busy || !password}>
		{busy ? t('common.checking') : t('login.submit')}
	</button>
</form>
