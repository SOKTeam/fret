<script lang="ts">
	import type { Snippet } from 'svelte';
	import { api, ApiError, type AccountView, type CarrierView } from '#lib/api.ts';

	// Carte d'un transporteur ou d'un transitaire : son compte, son état (tampon), ses actions.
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
		tone: 'ok' | 'ko' | 'quai' | 'customs' | 'notice';
		facts: [string, string][];
		keyHelp: string;
		onchange: () => void;
		children?: Snippet;
	} = $props();

	// Un compte par service dans l'interface (l'API en accepte plusieurs).
	const account = $derived<AccountView | undefined>(carrier.accounts[0]);

	let editing = $state(false);
	let key = $state('');
	let busy = $state(false);
	let error = $state('');

	async function run(fn: () => Promise<unknown>) {
		busy = true;
		error = '';
		try {
			await fn();
			editing = false;
			key = '';
			onchange();
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Action impossible.';
		} finally {
			busy = false;
		}
	}

	function save(e: SubmitEvent) {
		e.preventDefault();
		if (!key.trim()) return;
		run(() =>
			account
				? api.patch(`/accounts/${account.id}`, { apiKey: key })
				: api.post('/accounts', { plugin: carrier.name, apiKey: key })
		);
	}
	const check = () => run(() => api.post(`/accounts/${account!.id}/check`));
	const toggle = () =>
		run(() => api.patch(`/accounts/${account!.id}`, { enabled: !account!.enabled }));
	function remove() {
		if (!account) return;
		if (!confirm(`Retirer le compte ${carrier.title} ? La clé sera effacée de Fret.`)) return;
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

	{#if editing || !account}
		<form class="key" onsubmit={save}>
			<label class="sr-only" for="key-{carrier.name}">Clé d'API {carrier.title}</label>
			<input
				id="key-{carrier.name}"
				class="input"
				type="password"
				autocomplete="off"
				spellcheck="false"
				placeholder={account ? 'Nouvelle clé d’API' : 'Clé d’API'}
				bind:value={key}
			/>
			<button class="btn btn-secondary" type="submit" disabled={busy || !key.trim()}>
				{busy ? 'Vérification…' : account ? 'Remplacer' : 'Ajouter'}
			</button>
			{#if account}
				<button class="btn btn-ghost" type="button" onclick={() => (editing = false)}
					>Annuler</button
				>
			{/if}
		</form>
		<p class="help">{keyHelp}</p>
	{:else}
		<div class="row">
			<button class="btn btn-secondary" type="button" onclick={check} disabled={busy}>
				{busy ? 'Vérification…' : 'Tester'}
			</button>
			<button class="btn btn-ghost" type="button" onclick={() => (editing = true)} disabled={busy}>
				Changer la clé
			</button>
			<button class="btn btn-ghost" type="button" onclick={toggle} disabled={busy}>
				{account.enabled ? 'Désactiver' : 'Activer'}
			</button>
			<button class="btn btn-ghost danger" type="button" onclick={remove} disabled={busy}>
				Retirer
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
	.tone-quai {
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
		gap: 8px;
	}
	.key .input {
		flex: 1;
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
