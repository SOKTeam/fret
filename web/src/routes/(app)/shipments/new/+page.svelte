<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api, ApiError, type CheckResult, type PackageView } from '#lib/api.ts';
	import { bytes } from '#lib/format.ts';
	import { priorities, type Priority } from '#lib/statuses.ts';
	import ScreenTitle from '#lib/components/ScreenTitle.svelte';

	let text = $state('');
	let name = $state('');
	let dir = $state('');
	let priority = $state<Priority>('standard');
	let password = $state('');
	let busy = $state(false);
	let error = $state('');

	interface Parsed {
		url: string;
		name: string;
		host: string;
	}

	// Même règle que le serveur : liens http(s), sans doublons, le reste est ignoré.
	const parsed = $derived.by(() => {
		const links: Parsed[] = [];
		// Variables locales au calcul : pas besoin de réactivité.
		// eslint-disable-next-line svelte/prefer-svelte-reactivity
		const seen = new Set<string>();
		let ignored = 0;
		for (const tok of text.split(/\s+/).filter(Boolean)) {
			let u: URL;
			try {
				// eslint-disable-next-line svelte/prefer-svelte-reactivity
				u = new URL(tok);
			} catch {
				ignored++;
				continue;
			}
			if ((u.protocol !== 'http:' && u.protocol !== 'https:') || !u.hostname) {
				ignored++;
				continue;
			}
			u.hash = '';
			if (seen.has(u.href)) continue;
			seen.add(u.href);
			const last = decodeURIComponent(u.pathname.split('/').filter(Boolean).pop() ?? '');
			links.push({
				url: u.href,
				name: last || '(nom donné au départ)',
				host: u.hostname.replace(/^www\./, '')
			});
		}
		return { links, ignored };
	});

	// Vérification des liens auprès des transporteurs, 0,7 s après la dernière frappe.

	let checks = $state(new Map<string, CheckResult>());
	let checking = $state(false);
	let checkTimer: ReturnType<typeof setTimeout> | undefined;
	let checkSeq = 0;
	$effect(() => {
		const urls = parsed.links.map((l) => l.url).filter((u) => !checks.has(u));
		clearTimeout(checkTimer);
		if (!urls.length) return;
		checkTimer = setTimeout(async () => {
			const seq = ++checkSeq;
			checking = true;
			try {
				const res = await api.post<{ results: CheckResult[] }>('/links/check', {
					links: urls.slice(0, 100)
				});
				// eslint-disable-next-line svelte/prefer-svelte-reactivity
				const next = new Map(checks);
				for (const r of res.results) next.set(r.url, r);
				checks = next;
			} catch {
				// vérification indicative : l'envoi reste possible
			} finally {
				if (seq === checkSeq) checking = false;
			}
		}, 700);
		return () => clearTimeout(checkTimer);
	});

	const offline = $derived(parsed.links.filter((l) => checks.get(l.url)?.online === 'offline'));
	const sendable = $derived(parsed.links.filter((l) => checks.get(l.url)?.online !== 'offline'));
	const totalSize = $derived(
		sendable.reduce((n, l) => {
			const s = checks.get(l.url)?.size ?? -1;
			return s > 0 ? n + s : n;
		}, 0)
	);
	const count = $derived(sendable.length);
	const hosts = $derived([
		...new Set(parsed.links.map((l) => checks.get(l.url)?.hoster || l.host))
	]);
	const defaultName = $derived(
		count === 1 ? parsed.links[0].name : count > 1 ? `Envoi de ${count} colis` : 'Nouvel envoi'
	);
	const priorityLabel = $derived(priorities.find((p) => p.value === priority)?.label ?? '');

	async function ship(e: SubmitEvent) {
		e.preventDefault();
		if (!count) return;
		busy = true;
		error = '';
		try {
			await api.post<PackageView>('/packages', {
				name,
				dir,
				priority,
				password,
				links: sendable.map((l) => l.url)
			});
			await goto(resolve('/(app)'));
		} catch (err) {
			error = err instanceof ApiError ? err.message : "L'envoi n'a pas pu partir.";
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Nouvel envoi · Fret</title></svelte:head>

<div>
	<a class="crumb mono" href={resolve('/(app)')}>← Le quai</a>
	<ScreenTitle
		title="Nouvel envoi"
		subtitle="Colle des liens : Fret reconnaît chaque colis et prépare l'étiquette."
	/>
</div>

<form class="ship" onsubmit={ship}>
	<div class="col">
		<section class="step">
			<h2 class="stencil"><span>1</span>Bordereau</h2>
			<label class="sr-only" for="links">Liens à expédier</label>
			<!-- svelte-ignore a11y_autofocus -->
			<textarea
				id="links"
				class="input"
				bind:value={text}
				autofocus
				spellcheck="false"
				placeholder="https://exemple.fr/fichier.zip&#10;https://exemple.fr/autre-fichier.iso"
			></textarea>
			<p class="hint mono">
				{count} colis détecté{count > 1 ? 's' : ''}{parsed.ignored
					? ` · ${parsed.ignored} fragment${parsed.ignored > 1 ? 's' : ''} ignoré${parsed.ignored > 1 ? 's' : ''}`
					: ''}{checking ? ' · vérification…' : ''}
			</p>
			{#if count}
				<div class="parsed-wrap">
					<div class="parsed">
						<div class="h">
							<span>Colis détecté</span><span>Transporteur</span><span>Poids</span><span
								>Disponibilité</span
							>
						</div>
						{#each parsed.links as l (l.url)}
							{@const c = checks.get(l.url)}
							<div>
								<span class="fn" title={c?.note || l.url}>{c?.name || l.name}</span>
								<span>{c?.hoster || l.host}</span>
								<span class="mono">{c && c.size > 0 ? bytes(c.size) : '-'}</span>
								{#if !c}
									<span class="mono muted">…</span>
								{:else if c.online === 'online'}
									<span class="ok">● Disponible</span>
								{:else if c.online === 'offline'}
									<span class="ko">● Introuvable</span>
								{:else}
									<span class="muted" title={c.note}>○ Au départ</span>
								{/if}
							</div>
						{/each}
					</div>
				</div>
			{/if}
		</section>

		<section class="step">
			<h2 class="stencil"><span>2</span>Expédition</h2>
			<div class="opts">
				<div class="field">
					<label for="name">Nom de l'envoi</label>
					<input
						id="name"
						class="input"
						bind:value={name}
						maxlength="120"
						placeholder={defaultName}
					/>
				</div>
				<div class="field">
					<label for="password">Mot de passe</label>
					<input
						id="password"
						class="input"
						type="password"
						autocomplete="off"
						bind:value={password}
						placeholder="aucun"
						aria-describedby="password-hint"
					/>
					<span class="hint" id="password-hint">Liens protégés (et archives, en 0.4).</span>
				</div>
				<div class="field">
					<label for="dir">Entrepôt</label>
					<div class="dir">
						<span class="mono">entrepôt/</span>
						<input
							id="dir"
							class="input"
							bind:value={dir}
							placeholder="dossier (facultatif)"
							aria-describedby="dir-hint"
						/>
					</div>
					<span class="hint" id="dir-hint"
						>Ex. « séries/doc ». Vide : à la racine de l'entrepôt.</span
					>
				</div>
			</div>
		</section>

		<section class="step">
			<h2 class="stencil"><span>3</span>Priorité</h2>
			<div class="choice" role="radiogroup" aria-label="Priorité">
				{#each priorities as p (p.value)}
					<button
						type="button"
						role="radio"
						aria-checked={priority === p.value}
						onclick={() => (priority = p.value)}
					>
						<b>{p.label}</b><span>{p.hint}</span>
					</button>
				{/each}
			</div>
		</section>
	</div>

	<aside class="preview">
		<span class="caps">Aperçu de l'étiquette</span>
		<div class="lbl">
			<div class="r1"><b>ENVOI · N° AU DÉPART</b><span>{count} colis</span></div>
			<div class="fn">{name || defaultName}</div>
			<span class="stamp">{count ? 'Prêt' : 'Vide'}</span>
			<div class="grid">
				<div>
					<small>Transporteur</small>{hosts.length
						? hosts.slice(0, 2).join(', ') + (hosts.length > 2 ? '…' : '')
						: '-'}
				</div>
				<div><small>Priorité</small>{priorityLabel}</div>
				<div><small>Poids total</small>{totalSize > 0 ? bytes(totalSize) : '-'}</div>
				<div><small>Mot de passe</small>{password ? 'oui' : 'aucun'}</div>
				<div class="wide"><small>Entrepôt</small>entrepôt/{dir.trim()}</div>
			</div>
			<div class="track">
				<span><i></i>Pris en charge</span><span><i></i>En transit</span><span><i></i>Livré</span
				><span><i></i>Déballé</span>
			</div>
		</div>
		{#if error}<p class="alert" role="alert">{error}</p>{/if}
		<button class="btn btn-primary btn-big" type="submit" disabled={!count || busy}>
			{busy ? 'Expédition…' : count ? `Expédier ${count} colis` : 'Expédier'}
		</button>
		{#if offline.length}
			<span class="mono note"
				>{offline.length} colis introuvable{offline.length > 1
					? 's seront écartés'
					: ' sera écarté'}</span
			>
		{/if}
	</aside>
</form>

<style>
	.crumb {
		color: var(--text-2);
		text-decoration: none;
	}
	.crumb:hover {
		color: var(--text);
	}
	.ship {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 320px;
		gap: 24px;
	}
	.col {
		display: flex;
		flex-direction: column;
		gap: 22px;
		min-width: 0;
	}
	.step h2 {
		margin: 0 0 10px;
		font-size: 26px;
		display: flex;
		gap: 10px;
		align-items: baseline;
	}
	.step h2 span {
		color: var(--accent-text);
	}
	textarea.input {
		min-height: 140px;
		font-family: var(--font-mono);
		font-size: 13px;
		line-height: 1.6;
		resize: vertical;
	}
	.hint {
		margin: 6px 0 0;
		color: var(--text-2);
		font-size: 12px;
	}
	.parsed-wrap {
		margin-top: 10px;
		overflow-x: auto;
	}
	.parsed {
		border: 1px solid var(--line);
		background: var(--surface);
		max-height: 260px;
		overflow-y: auto;
	}
	.parsed div {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 120px 80px 120px;
		min-width: 520px;
		gap: 10px;
		padding: 8px 12px;
		border-bottom: 1px solid var(--line);
		font-size: 13px;
		align-items: center;
	}
	.parsed div:last-child {
		border-bottom: 0;
	}
	.parsed .h {
		font-family: var(--font-mono);
		font-size: 10px;
		text-transform: uppercase;
		letter-spacing: 0.08em;
		color: var(--text-2);
		position: sticky;
		top: 0;
		background: var(--surface);
	}
	.parsed .fn {
		font-family: var(--font-mono);
		font-size: 12px;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.ok {
		color: var(--ok);
		font-weight: 600;
	}
	.ko {
		color: var(--err);
		font-weight: 600;
	}
	.muted {
		color: var(--text-3);
	}
	.note {
		color: var(--text-2);
		text-align: center;
	}
	.opts {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 14px;
	}
	.dir {
		display: flex;
		align-items: center;
		gap: 6px;
	}
	.dir .mono {
		color: var(--text-2);
	}
	.choice {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 10px;
	}
	.choice button {
		font: inherit;
		color: var(--text);
		border: 1px solid var(--line-2);
		border-radius: var(--r);
		padding: 12px;
		background: var(--surface);
		display: flex;
		flex-direction: column;
		gap: 2px;
		text-align: left;
		cursor: pointer;
	}
	.choice button span {
		font-size: 12px;
		color: var(--text-2);
	}
	.choice button[aria-checked='true'] {
		border-color: var(--accent);
		box-shadow: 0 0 0 1px var(--accent);
		background: var(--accent-soft);
	}
	.preview {
		display: flex;
		flex-direction: column;
		gap: 12px;
		position: sticky;
		top: 76px;
		align-self: start;
	}
	.lbl {
		background: var(--label);
		color: var(--label-ink);
		border: 1px solid var(--label-line);
		border-radius: var(--r);
		display: flex;
		flex-direction: column;
		position: relative;
		overflow: hidden;
		box-shadow: var(--shadow);
	}
	.r1 {
		display: flex;
		justify-content: space-between;
		align-items: center;
		padding: 7px 12px;
		border-bottom: 2px solid var(--label-ink);
		font-family: var(--font-mono);
		font-size: 12px;
	}
	.r1 b {
		letter-spacing: 0.04em;
	}
	.lbl .fn {
		padding: 10px 12px 18px;
		font-weight: 700;
		font-size: 17px;
		line-height: 1.15;
		word-break: break-word;
		padding-right: 90px;
	}
	.lbl .stamp {
		position: absolute;
		right: 10px;
		top: 44px;
		background: rgb(244 243 236 / 0.9);
		font-size: 19px;
		transform: rotate(-8deg);
		color: #5d5c57;
	}
	.grid {
		display: grid;
		grid-template-columns: 1fr 1fr;
		border-top: 1px solid var(--label-ink);
	}
	.grid div {
		padding: 6px 12px;
		border-bottom: 1px solid var(--label-line);
		font-size: 13px;
		font-weight: 600;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.grid div:nth-child(odd):not(.wide) {
		border-right: 1px solid var(--label-line);
	}
	.grid .wide {
		grid-column: 1 / -1;
		font-family: var(--font-mono);
		font-size: 12px;
	}
	.grid small {
		display: block;
		font-family: var(--font-mono);
		font-size: 10px;
		font-weight: 500;
		letter-spacing: 0.08em;
		text-transform: uppercase;
		color: var(--label-2);
	}
	.track {
		display: grid;
		grid-template-columns: repeat(4, 1fr);
		gap: 4px;
		padding: 10px 12px 12px;
	}
	.track span {
		display: flex;
		flex-direction: column;
		gap: 4px;
		font-family: var(--font-mono);
		font-size: 9.5px;
		text-transform: uppercase;
		color: #8a8982;
	}
	.track i {
		height: 6px;
		background: #dddbd2;
		display: block;
	}
	@media (max-width: 900px) {
		.ship {
			grid-template-columns: minmax(0, 1fr);
		}
		.preview {
			position: static;
		}
	}
	@media (max-width: 620px) {
		.opts,
		.choice {
			grid-template-columns: minmax(0, 1fr);
		}
	}
</style>
