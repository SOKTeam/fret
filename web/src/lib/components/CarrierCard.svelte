<script lang="ts">
	import type { Snippet } from 'svelte';
	import { api, ApiError, type AccountView, type CarrierView } from '#lib/api.ts';
	import { errorMessage } from '#lib/errors.ts';
	import { t } from '#lib/i18n/index.svelte.ts';

	// Card of a carrier or forwarder: its account, its state (stamp), its actions.
	let {
		carrier,
		color,
		short,
		subtitle,
		stamp,
		tone,
		facts,
		keyHelp,
		onchange,
		children
	}: {
		carrier: CarrierView;
		color: string;
		short: string;
		subtitle: string;
		stamp: string;
		tone: 'ok' | 'ko' | 'dock' | 'customs' | 'notice';
		facts: [string, string][];
		keyHelp: string;
		onchange: () => void;
		children?: Snippet;
	} = $props();

	// One account per service in the UI (the API accepts several).
	const account = $derived<AccountView | undefined>(carrier.accounts[0]);
	// Services that ask for a user name, and what goes with it (password or premium key).
	const withLogin = $derived(
		carrier.credentials === 'login_password' || carrier.credentials === 'login_key'
	);
	const secretLabel = $derived(
		carrier.credentials === 'login_password'
			? t('carrier.password')
			: carrier.credentials === 'login_key'
				? t('carrier.premiumKey')
				: t('carrier.apiKey')
	);

	let editing = $state(false);
	let key = $state('');
	let login = $state('');
	let busy = $state(false);
	let error = $state('');

	async function run(fn: () => Promise<unknown>) {
		busy = true;
		error = '';
		try {
			await fn();
			editing = false;
			key = '';
			login = '';
			onchange();
		} catch (err) {
			error = err instanceof ApiError ? errorMessage(err) : t('error.generic');
		} finally {
			busy = false;
		}
	}

	function save(e: SubmitEvent) {
		e.preventDefault();
		if (!ready) return;
		const body: Record<string, string> = { apiKey: key };
		if (withLogin) body.login = login.trim() || account?.login || '';
		run(() =>
			account
				? api.patch(`/accounts/${account.id}`, body)
				: api.post('/accounts', { plugin: carrier.name, ...body })
		);
	}
	// A user name is needed for a new account; when replacing, the saved one is kept if left empty.
	const ready = $derived(!!key.trim() && (!withLogin || !!login.trim() || !!account?.login));
	const check = () => run(() => api.post(`/accounts/${account!.id}/check`));
	const toggle = () =>
		run(() => api.patch(`/accounts/${account!.id}`, { enabled: !account!.enabled }));
	function remove() {
		if (!account) return;
		if (!confirm(t('carrier.removeConfirm', { name: carrier.title }))) return;
		run(() => api.delete(`/accounts/${account.id}`));
	}
</script>

<article class="car" style:--c={color} aria-labelledby="car-{carrier.name}">
	<div class="nm">
		<i aria-hidden="true">{short}</i>
		<div>
			<b class="stencil" id="car-{carrier.name}">{carrier.title}</b>
			<small>{subtitle}</small>
		</div>
	</div>
	<span class="stamp tone-{tone}">{stamp}</span>

	<dl class="kv">
		{#each facts as [k, v] (k)}
			<div>
				<dt>{k}</dt>
				<dd>{v}</dd>
			</div>
		{/each}
	</dl>

	{#if account?.error && account.status !== 'ok'}
		<p class="err">{account.error}</p>
	{/if}
	{@render children?.()}

	{#if carrier.credentials === 'none'}
		<p class="help">{keyHelp}</p>
	{:else if editing || !account}
		<form class="key" onsubmit={save}>
			{#if withLogin}
				<label class="sr-only" for="login-{carrier.name}"
					>{t('carrier.login')} {carrier.title}</label
				>
				<input
					id="login-{carrier.name}"
					class="input"
					type="text"
					autocomplete="username"
					spellcheck="false"
					placeholder={account?.login || t('carrier.login')}
					bind:value={login}
				/>
			{/if}
			<label class="sr-only" for="key-{carrier.name}">{secretLabel} {carrier.title}</label>
			<input
				id="key-{carrier.name}"
				class="input"
				type="password"
				autocomplete={carrier.credentials === 'login_password' ? 'current-password' : 'off'}
				spellcheck="false"
				placeholder={account && !withLogin ? t('carrier.newApiKey') : secretLabel}
				bind:value={key}
			/>
			<button class="btn btn-secondary" type="submit" disabled={busy || !ready}>
				{busy ? t('common.checking') : account ? t('carrier.replace') : t('carrier.add')}
			</button>
			{#if account}
				<button class="btn btn-ghost" type="button" onclick={() => (editing = false)}
					>{t('common.cancel')}</button
				>
			{/if}
		</form>
		<p class="help">{keyHelp}</p>
	{:else}
		<div class="row">
			<button class="btn btn-secondary" type="button" onclick={check} disabled={busy}>
				{busy ? t('common.checking') : t('carrier.test')}
			</button>
			<button class="btn btn-ghost" type="button" onclick={() => (editing = true)} disabled={busy}>
				{withLogin ? t('carrier.changeLogin') : t('carrier.changeKey')}
			</button>
			<button class="btn btn-ghost" type="button" onclick={toggle} disabled={busy}>
				{account.enabled ? t('carrier.disable') : t('carrier.enable')}
			</button>
			<button class="btn btn-ghost danger" type="button" onclick={remove} disabled={busy}>
				{t('carrier.remove')}
			</button>
		</div>
	{/if}
	{#if error}<p class="err" role="alert">{error}</p>{/if}
</article>

<style>
	.car {
		background: var(--surface);
		border: 1px solid var(--line);
		border-top: 6px solid var(--c);
		display: flex;
		flex-direction: column;
		gap: 10px;
		padding: 14px;
		position: relative;
		min-width: 0;
	}
	.nm {
		display: flex;
		align-items: center;
		gap: 10px;
		padding-right: 120px;
	}
	.nm i {
		width: 34px;
		height: 34px;
		flex: none;
		display: grid;
		place-items: center;
		background: var(--c);
		color: #111213;
		font-family: var(--font-stencil);
		font-weight: 900;
		font-size: 18px;
		font-style: normal;
	}
	.nm b {
		display: block;
		font-size: 24px;
		line-height: 1;
	}
	.nm small {
		display: block;
		font-size: 12px;
		color: var(--text-2);
	}
	.stamp {
		position: absolute;
		right: 14px;
		top: 18px;
		font-size: 15px;
	}
	.tone-ok {
		color: var(--ok);
	}
	.tone-ko {
		color: var(--err);
	}
	.tone-dock {
		color: var(--text-2);
	}
	.tone-customs {
		color: var(--info);
	}
	.tone-notice {
		color: var(--warn);
	}
	.kv {
		margin: 0;
		font-size: 13px;
		display: flex;
		flex-direction: column;
		gap: 2px;
	}
	.kv div {
		display: flex;
		gap: 6px;
	}
	.kv dt {
		color: var(--text-2);
	}
	.kv dd {
		margin: 0;
		font-weight: 600;
		overflow-wrap: anywhere;
	}
	.err {
		margin: 0;
		font-size: 13px;
		color: var(--err);
		overflow-wrap: anywhere;
	}
	.key {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
	}
	.key .input {
		flex: 1 1 140px;
		min-width: 0;
		font-family: var(--font-mono);
		font-size: 13px;
	}
	.help {
		margin: -4px 0 0;
		font-size: 12px;
		color: var(--text-3);
	}
	.row {
		display: flex;
		flex-wrap: wrap;
		gap: 6px;
	}
	.row .btn {
		font-size: 13px;
		padding: 6px 10px;
	}
	.danger {
		color: var(--err);
	}
</style>
