<script lang="ts">
	import type { Snippet } from 'svelte';
	import { api, ApiError, type AccountView, type CarrierView } from '#lib/api.ts';
	import { errorMessage } from '#lib/errors.ts';
	import { t } from '#lib/i18n/index.svelte.ts';
	import InkStamp from './InkStamp.svelte';
	import { dateTime } from '#lib/format.ts';

	// A carrier or forwarder in the scene: its paper tag (name, domains, account) stamped with
	// its state, then its facts, its account and actions.
	let {
		carrier,
		kind,
		subtitle,
		stamp,
		tone,
		facts,
		keyHelp,
		onchange,
		children
	}: {
		carrier: CarrierView;
		kind: 'debrid' | 'hoster';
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
	const domains = $derived.by(() => {
		const list = carrier.domains ?? [];
		return list.length > 3
			? `${list.slice(0, 3).join(' · ')} +${list.length - 3}`
			: list.join(' · ');
	});
	const accountName = $derived(
		account
			? account.username || account.label || account.keyHint || t('carrier.account')
			: t('common.none')
	);
</script>

<div class="tag-wrap">
	<svg width="0" height="0" class="defs" aria-hidden="true">
		<filter id="fret-ink" x="-10%" y="-10%" width="120%" height="120%">
			<feTurbulence type="fractalNoise" baseFrequency="0.85" numOctaves="2" seed="7" result="n" />
			<feColorMatrix
				in="n"
				type="matrix"
				values="0 0 0 0 0  0 0 0 0 0  0 0 0 0 0  0 0 0 -1.5 1.62"
				result="m"
			/>
			<feComposite in="SourceGraphic" in2="m" operator="in" result="s" />
			<feDisplacementMap in="s" in2="n" scale="0.9" />
		</filter>
	</svg>
	<div class="halo" aria-hidden="true"></div>
	<div class="shadow">
		<article class="tag" aria-label={carrier.title}>
			<header class="head">
				<span class="brand"
					><svg
						viewBox="0 0 512 508"
						width="13"
						height="13"
						fill="none"
						stroke="currentColor"
						stroke-width="48"
						stroke-linejoin="round"
						stroke-linecap="round"
						aria-hidden="true"
						><path d="M124 121 256 62 442 146 256 229 70 146 70 360 256 446 442 360 442 146" /><path
							d="M256 284V446"
						/></svg
					>FRET</span
				>
				<span>{kind === 'debrid' ? t('tag.forwarder') : t('tag.carrier')}</span>
			</header>
			<div class="title">{carrier.title}</div>
			{#if domains}<div class="domains">{domains}</div>{/if}
			<div class="band">
				<div class="k">{t('tag.account')}</div>
				<div class="v">{accountName}</div>
			</div>
			<div class="tear" aria-hidden="true"></div>
			<div class="stub">
				<InkStamp
					label={stamp}
					top="FRET · {kind === 'debrid' ? t('tag.forwarder') : t('tag.carrier')}"
					sub={account?.checkedAt ? dateTime(account.checkedAt) : subtitle}
					{tone}
				/>
			</div>
		</article>
	</div>
</div>
<div class="floor" aria-hidden="true"></div>
<h2 class="display name" id="car-{carrier.name}">{carrier.title}</h2>
<p class="sub">{subtitle}</p>

<dl class="sheet wrap">
	{#each facts as [k, v] (k)}
		<div>
			<dt>{k}</dt>
			<dd title={v}>{v}</dd>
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
			<label class="sr-only" for="login-{carrier.name}">{t('carrier.login')} {carrier.title}</label>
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
		<div class="actions">
			<button class="btn btn-sm btn-primary" type="submit" disabled={busy || !ready}>
				{busy ? t('common.checking') : account ? t('carrier.replace') : t('carrier.add')}
			</button>
			{#if account}
				<button class="btn btn-sm" type="button" onclick={() => (editing = false)}
					>{t('common.cancel')}</button
				>
			{/if}
		</div>
	</form>
	<p class="help">{keyHelp}</p>
{:else}
	<div class="actions">
		<button class="btn btn-sm" type="button" onclick={check} disabled={busy}>
			{busy ? t('common.checking') : t('carrier.test')}
		</button>
		<button class="btn btn-sm" type="button" onclick={() => (editing = true)} disabled={busy}>
			{withLogin ? t('carrier.changeLogin') : t('carrier.changeKey')}
		</button>
		<button class="btn btn-sm" type="button" onclick={toggle} disabled={busy}>
			{account.enabled ? t('carrier.disable') : t('carrier.enable')}
		</button>
		<button class="btn btn-sm btn-danger" type="button" onclick={remove} disabled={busy}>
			{t('carrier.remove')}
		</button>
	</div>
{/if}
{#if error}<p class="err" role="alert">{error}</p>{/if}

<style>
	/* The carrier's tag stands on the scene like the parcel labels. */
	.tag-wrap {
		position: relative;
		margin-top: 16px;
		width: 272px;
		transform: rotate(-1.5deg);
	}
	.defs {
		position: absolute;
	}
	.halo {
		position: absolute;
		inset: 10% -14% 0;
		border-radius: 50%;
		background: radial-gradient(closest-side, var(--ambient), transparent);
		filter: blur(10px);
	}
	.shadow {
		position: relative;
		filter: drop-shadow(0 1px 0 rgb(0 0 0 / 0.35)) drop-shadow(0 22px 22px var(--label-shadow));
	}
	.tag {
		--stub: 96px;
		background: var(--label-grad);
		color: var(--label-ink);
		border-radius: 10px;
		box-shadow: inset 0 0 0 1px var(--label-edge);
		overflow: hidden;
		mask:
			radial-gradient(circle 8px at 0 calc(100% - var(--stub)), transparent 7.5px, #000 8px) left /
				51% 100% no-repeat,
			radial-gradient(circle 8px at 100% calc(100% - var(--stub)), transparent 7.5px, #000 8px)
				right / 51% 100% no-repeat;
	}
	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		padding: 11px 16px 9px;
		border-bottom: 3px solid var(--label-ink);
		font: 600 10px/12px var(--font-mono);
		letter-spacing: 0.08em;
	}
	.brand {
		display: flex;
		align-items: center;
		gap: 6px;
		letter-spacing: 0.18em;
	}
	.title {
		padding: 12px 16px 0;
		font: 650 28px/32px var(--font-display);
		letter-spacing: -0.04em;
		overflow-wrap: anywhere;
	}
	.domains {
		padding: 4px 16px 0;
		font: 10px/14px var(--font-mono);
		color: var(--label-2);
	}
	.band {
		margin-top: 12px;
		padding: 7px 16px 8px;
		background: var(--label-ink);
		color: #f4f3ec;
	}
	.band .k {
		font-size: 8px;
		line-height: 10px;
		font-weight: 600;
		letter-spacing: 0.16em;
		opacity: 0.7;
	}
	.band .v {
		font: 12px/16px var(--font-mono);
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.tear {
		margin: 14px 12px 0;
		border-top: 1.5px dashed rgb(17 18 19 / 0.3);
	}
	.stub {
		height: calc(var(--stub) - 2px);
		display: grid;
		place-items: center;
	}
	.stub :global(svg) {
		transform: rotate(-6deg);
	}
	.floor {
		margin-top: 18px;
		width: 240px;
		height: 16px;
		border-radius: 50%;
		background: radial-gradient(closest-side, var(--floor), transparent);
	}
	.name {
		margin: 22px 0 0;
		font-size: 30px;
		line-height: 34px;
		text-align: center;
	}
	.sub {
		margin: 4px 0 22px;
		font-size: 15px;
		color: var(--text-2);
		text-align: center;
	}
	.err {
		margin: 16px 0 0;
		width: 100%;
		font-size: 13px;
		color: var(--err);
		overflow-wrap: anywhere;
	}
	.key {
		margin-top: 22px;
		width: 100%;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.key .input {
		font-family: var(--font-mono);
		font-size: 13px;
	}
	.actions {
		margin-top: 22px;
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
		justify-content: center;
	}
	.key .actions {
		margin-top: 4px;
	}
	.help {
		margin: 14px 0 0;
		width: 100%;
		font-size: 13px;
		line-height: 18px;
		color: var(--text-2);
	}
</style>
