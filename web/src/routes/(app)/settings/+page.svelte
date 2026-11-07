<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import {
		api,
		ApiError,
		type ApiToken,
		type CreatedToken,
		type Health,
		type CollecteSettings,
		type QueueSettings,
		type UnpackSettings
	} from '#lib/api.ts';
	import { setAuthState } from '#lib/auth.ts';
	import { theme, type ThemeChoice } from '#lib/theme.svelte.ts';
	import ScreenTitle from '#lib/components/ScreenTitle.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const protectedByPassword = $derived(data.auth.mode === 'password');

	const themes: { value: ThemeChoice; label: string; hint: string }[] = [
		{ value: 'dark', label: 'Quai de nuit', hint: 'sombre' },
		{ value: 'light', label: 'Quai de jour', hint: 'clair' },
		{ value: 'auto', label: 'Auto', hint: 'selon le système' }
	];

	let version = $state('');
	onMount(async () => {
		version = (await api.get<Health>('/health').catch(() => null))?.version ?? '';
		await loadTokens();
	});

	const message = (err: unknown) => (err instanceof ApiError ? err.message : 'Erreur inattendue.');

	// ---------- Le quai ----------
	let slots = $state(3);
	let speedMB = $state(0); // gabarit en Mo/s, 0 = illimité
	let segments = $state(4);
	let open = $state(true);
	let qError = $state('');
	let qSaved = $state(false);
	let qBusy = $state(false);

	onMount(async () => {
		try {
			const q = await api.get<QueueSettings>('/settings/queue');
			slots = q.slots;
			speedMB = Math.round((q.speedLimit / 1_000_000) * 10) / 10;
			segments = q.segments;
			open = q.open;
		} catch (err) {
			qError = message(err);
		}
	});

	// ---------- Collecte et déballage ----------
	let collecte = $state<CollecteSettings | null>(null);
	let unpackSet = $state<UnpackSettings | null>(null);
	let passwordsText = $state('');
	let pError = $state('');
	let pSaved = $state(false);

	onMount(async () => {
		try {
			collecte = await api.get<CollecteSettings>('/settings/collecte');
			unpackSet = await api.get<UnpackSettings>('/settings/unpack');
			passwordsText = unpackSet.passwords.join('\n');
		} catch (err) {
			pError = message(err);
		}
	});

	async function savePost(e: SubmitEvent) {
		e.preventDefault();
		if (!collecte || !unpackSet) return;
		pError = '';
		pSaved = false;
		try {
			collecte = await api.put<CollecteSettings>('/settings/collecte', {
				enabled: collecte.enabled,
				confirm: collecte.confirm
			});
			unpackSet = await api.put<UnpackSettings>('/settings/unpack', {
				auto: unpackSet.auto,
				deleteArchives: unpackSet.deleteArchives,
				passwords: passwordsText.split('\n')
			});
			passwordsText = unpackSet.passwords.join('\n');
			pSaved = true;
		} catch (err) {
			pError = message(err);
		}
	}

	async function saveQueue(e: SubmitEvent) {
		e.preventDefault();
		qBusy = true;
		qError = '';
		qSaved = false;
		try {
			await api.put<QueueSettings>('/settings/queue', {
				open,
				slots,
				segments,
				speedLimit: Math.round((speedMB || 0) * 1_000_000)
			});
			qSaved = true;
		} catch (err) {
			qError = message(err);
		} finally {
			qBusy = false;
		}
	}

	// ---------- Mot de passe ----------
	let current = $state('');
	let next = $state('');
	let pwError = $state('');
	let pwBusy = $state(false);

	async function changePassword(e: SubmitEvent) {
		e.preventDefault();
		pwBusy = true;
		pwError = '';
		try {
			await api.post('/auth/password', { current, next });
			// Toutes les sessions sont fermées : retour à l'accès.
			setAuthState(null);
			await goto(resolve('/(gate)/login'), { replaceState: true });
		} catch (err) {
			pwError = message(err);
		} finally {
			pwBusy = false;
		}
	}

	// ---------- Jetons d'API ----------
	let tokens = $state<ApiToken[]>([]);
	let tokenName = $state('');
	let tokenError = $state('');
	let created = $state<CreatedToken | null>(null);
	let copied = $state(false);

	async function loadTokens() {
		try {
			tokens = (await api.get<{ tokens: ApiToken[] }>('/tokens')).tokens;
		} catch (err) {
			tokenError = message(err);
		}
	}

	async function createToken(e: SubmitEvent) {
		e.preventDefault();
		tokenError = '';
		copied = false;
		try {
			created = await api.post<CreatedToken>('/tokens', { name: tokenName });
			tokenName = '';
			await loadTokens();
		} catch (err) {
			tokenError = message(err);
		}
	}

	async function revoke(t: ApiToken) {
		if (
			!confirm(`Révoquer le jeton « ${t.name} » ? Les scripts qui l'utilisent n'auront plus accès.`)
		)
			return;
		try {
			await api.delete(`/tokens/${t.id}`);
			if (created?.token.id === t.id) created = null;
			await loadTokens();
		} catch (err) {
			tokenError = message(err);
		}
	}

	async function copySecret() {
		if (!created) return;
		try {
			await navigator.clipboard.writeText(created.secret);
			copied = true;
		} catch {
			copied = false;
		}
	}

	const date = (iso: string | null) =>
		iso
			? new Intl.DateTimeFormat('fr-FR', { dateStyle: 'short', timeStyle: 'short' }).format(
					new Date(iso)
				)
			: 'jamais';
</script>

<svelte:head><title>Réglages · Fret</title></svelte:head>

<ScreenTitle title="Réglages" />

<div class="grid">
	<section class="panel" aria-labelledby="s-theme">
		<h2 class="stencil" id="s-theme">Apparence</h2>
		<div class="choice" role="radiogroup" aria-label="Thème">
			{#each themes as t (t.value)}
				<button
					type="button"
					role="radio"
					aria-checked={theme.choice === t.value}
					onclick={() => theme.set(t.value)}
				>
					<b>{t.label}</b><span>{t.hint}</span>
				</button>
			{/each}
		</div>
	</section>

	<section class="panel wide" aria-labelledby="s-queue">
		<h2 class="stencil" id="s-queue">Le quai</h2>
		<form class="queue" onsubmit={saveQueue}>
			<div class="field">
				<label for="q-slots">Portes de quai</label>
				<input
					id="q-slots"
					class="input"
					type="number"
					min="1"
					max="20"
					required
					bind:value={slots}
				/>
				<span class="hint">Colis transportés en même temps (1 à 20).</span>
			</div>
			<div class="field">
				<label for="q-speed">Gabarit (Mo/s)</label>
				<input id="q-speed" class="input" type="number" min="0" step="0.1" bind:value={speedMB} />
				<span class="hint">Débit maximal pour tout le quai. 0 : illimité.</span>
			</div>
			<div class="field">
				<label for="q-segments">Segments par colis</label>
				<input
					id="q-segments"
					class="input"
					type="number"
					min="1"
					max="16"
					required
					bind:value={segments}
				/>
				<span class="hint">Connexions parallèles pour un gros colis (1 à 16).</span>
			</div>
			<div class="field">
				<label for="q-open">Quai</label>
				<select id="q-open" class="input" bind:value={open}>
					<option value={true}>Ouvert : les colis partent</option>
					<option value={false}>Fermé : tout reste à quai</option>
				</select>
				<span class="hint">Horaires du quai : version 1.0.</span>
			</div>
			<div class="save">
				<button class="btn btn-secondary" type="submit" disabled={qBusy}>Enregistrer</button>
				{#if qSaved}<span class="mono ok-msg" role="status">Réglages appliqués</span>{/if}
			</div>
		</form>
		{#if qError}<p class="alert" role="alert">{qError}</p>{/if}
	</section>

	{#if collecte && unpackSet}
		<section class="panel wide" aria-labelledby="s-post">
			<h2 class="stencil" id="s-post">Collecte et déballage</h2>
			<form class="post" onsubmit={savePost}>
				<fieldset>
					<legend class="caps">Collecte (Click'n'Load)</legend>
					<label class="check">
						<input type="checkbox" bind:checked={collecte.enabled} />
						<span>Recevoir les liens envoyés par les sites et extensions</span>
					</label>
					<label class="check">
						<input type="checkbox" bind:checked={collecte.confirm} disabled={!collecte.enabled} />
						<span>Confirmer chaque envoi collecté avant son départ</span>
					</label>
					<p class="hint">
						{#if collecte.addr}
							À l'écoute sur <code class="mono">{collecte.addr}</code>. Le navigateur doit pouvoir
							joindre ce port sur la machine de Fret.
						{:else}
							Collecte coupée au démarrage (<code class="mono">FRET_COLLECTE_ADDR=off</code>).
						{/if}
						Sans confirmation, n'importe quelle page web visitée peut remplir le quai.
					</p>
				</fieldset>
				<fieldset>
					<legend class="caps">Déballage</legend>
					<label class="check">
						<input type="checkbox" bind:checked={unpackSet.auto} />
						<span>Déballer automatiquement les archives livrées (ZIP, RAR, 7z)</span>
					</label>
					<label class="check">
						<input type="checkbox" bind:checked={unpackSet.deleteArchives} />
						<span>Jeter les cartons : supprimer les archives après un déballage réussi</span>
					</label>
					<div class="field">
						<label for="pw-list">Mots de passe enregistrés</label>
						<textarea
							id="pw-list"
							class="input"
							rows="3"
							spellcheck="false"
							bind:value={passwordsText}
							placeholder="un par ligne"></textarea>
						<span class="hint">Essayés après celui de l'envoi, dans l'ordre.</span>
					</div>
				</fieldset>
				<div class="save">
					<button class="btn btn-secondary" type="submit">Enregistrer</button>
					{#if pSaved}<span class="mono ok-msg" role="status">Réglages appliqués</span>{/if}
				</div>
			</form>
			{#if pError}<p class="alert" role="alert">{pError}</p>{/if}
		</section>
	{/if}

	<section class="panel" aria-labelledby="s-access">
		<h2 class="stencil" id="s-access">Accès au quai</h2>
		{#if protectedByPassword}
			<form class="stack" onsubmit={changePassword}>
				<div class="field">
					<label for="pw-current">Mot de passe actuel</label>
					<input
						id="pw-current"
						class="input"
						type="password"
						autocomplete="current-password"
						required
						bind:value={current}
					/>
				</div>
				<div class="field">
					<label for="pw-next">Nouveau mot de passe</label>
					<input
						id="pw-next"
						class="input"
						type="password"
						autocomplete="new-password"
						minlength="8"
						required
						bind:value={next}
					/>
					<span class="hint">Au moins 8 caractères. Tous les appareils devront se reconnecter.</span
					>
				</div>
				{#if pwError}<p class="alert" role="alert">{pwError}</p>{/if}
				<div>
					<button class="btn btn-secondary" type="submit" disabled={pwBusy || !current || !next}>
						Changer le mot de passe
					</button>
				</div>
			</form>
		{:else}
			<p class="muted">
				L'authentification est désactivée (<code class="mono">FRET_AUTH=none</code>). Fret doit être
				protégé par ton reverse proxy.
			</p>
		{/if}
	</section>

	<section class="panel wide" aria-labelledby="s-tokens">
		<h2 class="stencil" id="s-tokens">Jetons d'API</h2>
		<p class="muted">
			Pour la ligne de commande et les scripts : en-tête <code class="mono"
				>Authorization: Bearer &lt;jeton&gt;</code
			>.
		</p>

		<form class="inline" onsubmit={createToken}>
			<div class="field">
				<label for="token-name">Nom du jeton</label>
				<input
					id="token-name"
					class="input"
					maxlength="60"
					placeholder="ex. CLI du NAS"
					bind:value={tokenName}
				/>
			</div>
			<button class="btn btn-secondary" type="submit" disabled={!tokenName.trim()}>Créer</button>
		</form>

		{#if created}
			<div class="secret" role="status">
				<p>
					Jeton <b>{created.token.name}</b> créé. Copie-le maintenant : il ne sera plus jamais affiché.
				</p>
				<div class="row">
					<code class="mono">{created.secret}</code>
					<button class="btn btn-secondary" type="button" onclick={copySecret}>
						{copied ? 'Copié' : 'Copier'}
					</button>
				</div>
			</div>
		{/if}

		{#if tokenError}<p class="alert" role="alert">{tokenError}</p>{/if}

		{#if tokens.length}
			<div class="table-wrap">
				<table>
					<thead>
						<tr><th>Nom</th><th>Début</th><th>Créé</th><th>Dernier usage</th><th></th></tr>
					</thead>
					<tbody>
						{#each tokens as t (t.id)}
							<tr>
								<td>{t.name}</td>
								<td class="mono">{t.prefix}…</td>
								<td class="mono">{date(t.createdAt)}</td>
								<td class="mono">{date(t.lastUsedAt)}</td>
								<td>
									<button class="btn btn-ghost" type="button" onclick={() => revoke(t)}>
										Révoquer
									</button>
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{:else}
			<p class="muted">Aucun jeton.</p>
		{/if}
	</section>

	<section class="panel" aria-labelledby="s-about">
		<h2 class="stencil" id="s-about">À propos</h2>
		<dl>
			<dt class="caps">Version</dt>
			<dd class="mono">{version || '-'}</dd>
			<dt class="caps">Accès</dt>
			<dd>{protectedByPassword ? 'Mot de passe' : 'Aucun (reverse proxy)'}</dd>
		</dl>
	</section>
</div>

<style>
	.grid {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 20px;
		align-items: start;
	}
	.wide {
		grid-column: 1 / -1;
	}
	.panel {
		display: flex;
		flex-direction: column;
		gap: 14px;
		min-width: 0;
	}
	h2 {
		margin: 0;
		font-size: var(--fs-h2);
		line-height: 1;
	}
	.muted {
		margin: 0;
		color: var(--text-2);
		font-size: 14px;
	}
	.stack {
		display: flex;
		flex-direction: column;
		gap: 14px;
	}
	.post {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 14px 24px;
	}
	.post fieldset {
		border: 0;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 10px;
		min-width: 0;
	}
	.post legend {
		padding: 0;
		margin-bottom: 4px;
	}
	.post .save {
		grid-column: 1 / -1;
		display: flex;
		align-items: center;
		gap: 12px;
	}
	.check {
		display: flex;
		gap: 10px;
		align-items: flex-start;
		font-size: 14px;
	}
	.check input {
		accent-color: var(--accent);
		width: 16px;
		height: 16px;
		margin-top: 2px;
		flex: none;
	}
	.hint {
		margin: 0;
		font-size: 13px;
		color: var(--text-2);
	}
	.queue {
		display: grid;
		grid-template-columns: repeat(4, minmax(0, 1fr));
		gap: 14px;
		align-items: start;
	}
	.queue .save {
		grid-column: 1 / -1;
		display: flex;
		align-items: center;
		gap: 12px;
	}
	.ok-msg {
		color: var(--ok);
	}
	.inline {
		display: flex;
		gap: 10px;
		align-items: flex-end;
	}
	.inline .field {
		flex: 1;
		max-width: 360px;
	}
	.choice {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 8px;
	}
	.choice button {
		font: inherit;
		color: var(--text);
		background: var(--surface-2);
		border: 1px solid var(--line-2);
		border-radius: var(--r);
		padding: 10px 12px;
		text-align: left;
		display: flex;
		flex-direction: column;
		gap: 2px;
		cursor: pointer;
	}
	.choice button span {
		font-size: 12px;
		color: var(--text-2);
	}
	.choice button[aria-checked='true'] {
		border-color: var(--accent);
		box-shadow: inset 0 0 0 1px var(--accent);
		background: var(--accent-soft);
	}
	.secret {
		background: var(--label);
		color: var(--label-ink);
		border-left: 6px solid var(--ok);
		padding: 12px 14px;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.secret p {
		margin: 0;
		font-size: 14px;
	}
	.secret .row {
		display: flex;
		gap: 10px;
		align-items: center;
		flex-wrap: wrap;
	}
	.secret code {
		word-break: break-all;
		flex: 1;
		min-width: 0;
	}
	.secret .btn-secondary {
		color: var(--label-ink);
		border-color: var(--label-line);
	}
	.table-wrap {
		overflow-x: auto;
	}
	table {
		width: 100%;
		border-collapse: collapse;
		font-size: 14px;
	}
	th {
		text-align: left;
		font-family: var(--font-mono);
		font-size: 11px;
		font-weight: 500;
		text-transform: uppercase;
		letter-spacing: 0.08em;
		color: var(--text-2);
		padding: 6px 8px;
		border-bottom: 2px solid var(--line-2);
	}
	td {
		padding: 6px 8px;
		border-bottom: 1px solid var(--line);
		white-space: nowrap;
	}
	td:last-child {
		text-align: right;
	}
	dl {
		margin: 0;
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 8px 16px;
		align-items: baseline;
	}
	dd {
		margin: 0;
	}
	@media (max-width: 980px) {
		.queue {
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}
	}
	@media (max-width: 760px) {
		.grid {
			grid-template-columns: minmax(0, 1fr);
		}
		.queue,
		.post {
			grid-template-columns: minmax(0, 1fr);
		}
		.inline {
			flex-direction: column;
			align-items: stretch;
		}
		.inline .field {
			max-width: none;
		}
		.choice {
			grid-template-columns: minmax(0, 1fr);
		}
	}
</style>
