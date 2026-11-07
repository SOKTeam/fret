<script lang="ts">
	import { onDestroy } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api, ApiError, type FileDetail, type FileView, type ProgressEvent } from '#lib/api.ts';
	import { bytes, clockSeconds, dateTime, eta, percent, speed } from '#lib/format.ts';
	import { live } from '#lib/live.svelte.ts';
	import {
		canPause,
		canResume,
		isActive,
		priorities,
		statuses,
		type Priority,
		type Status
	} from '#lib/statuses.ts';
	import Stamp from '#lib/components/Stamp.svelte';

	let detail = $state<FileDetail | null>(null);
	let notFound = $state(false);
	let error = $state('');
	let busy = $state(false);

	const id = $derived(page.params.id ?? '');
	const file = $derived(detail?.file);

	async function load() {
		try {
			detail = await api.get<FileDetail>(`/files/${encodeURIComponent(id)}`);
			notFound = false;
		} catch (err) {
			if (err instanceof ApiError && err.status === 404) notFound = true;
			else error = err instanceof ApiError ? err.message : 'Colis illisible.';
		}
	}

	// Rechargement au changement d'URL, puis suivi en direct.
	$effect(() => {
		void id;
		detail = null;
		load();
	});

	const stops = [
		live.on('file.updated', (d) => {
			if ((d as FileView).id === detail?.file.id) load();
		}),
		live.on('progress', (d) => {
			const x = (d as ProgressEvent).files.find((f) => f.id === detail?.file.id);
			if (x && detail) {
				detail.file.received = x.received;
				detail.file.speed = x.speed;
			}
		}),
		live.on('file.removed', (d) => {
			if ((d as { id: number }).id === detail?.file.id) goto(resolve('/(app)'));
		})
	];
	// Les segments ne passent pas par le flux : on les relit chaque seconde pendant le transit.
	const poll = setInterval(() => {
		if (detail && detail.file.status === 'downloading') load();
	}, 1000);
	onDestroy(() => {
		stops.forEach((s) => s());
		clearInterval(poll);
	});

	async function act(fn: () => Promise<unknown>) {
		busy = true;
		error = '';
		try {
			await fn();
			await load();
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Action impossible.';
		} finally {
			busy = false;
		}
	}

	const pause = () => act(() => api.post(`/files/${file!.id}/pause`));
	const resume = () => act(() => api.post(`/files/${file!.id}/resume`));
	async function remove() {
		if (!file) return;
		const msg =
			file.status === 'finished'
				? `Retirer ${file.number} du quai ? Le fichier livré reste dans l'entrepôt.`
				: `Supprimer ${file.number} ? Le transfert en cours et son fichier partiel seront effacés.`;
		if (!confirm(msg)) return;
		await act(() => api.delete(`/files/${file.id}`));
		await goto(resolve('/(app)'));
	}

	const setPriority = (p: Priority) =>
		act(() => api.patch(`/packages/${detail!.package.id}`, { priority: p }));
	const toFront = () => act(() => api.patch(`/packages/${detail!.package.id}`, { position: 0 }));
	const pausePackage = () => act(() => api.post(`/packages/${detail!.package.id}/pause`));
	let unpackPassword = $state('');
	const retryUnpack = () =>
		act(() =>
			api.post(
				`/packages/${detail!.package.id}/unpack`,
				unpackPassword ? { password: unpackPassword } : {}
			)
		);
	const resumePackage = () => act(() => api.post(`/packages/${detail!.package.id}/resume`));
	async function removePackage() {
		if (!detail) return;
		if (
			!confirm(
				`Supprimer l'envoi « ${detail.package.name} » et tous ses colis ? Les fichiers livrés restent dans l'entrepôt.`
			)
		)
			return;
		await act(() => api.delete(`/packages/${detail!.package.id}`));
		await goto(resolve('/(app)'));
	}

	// Suivi : Pris en charge → En transit → Livré → Déballé.
	const steps = ['Pris en charge', 'En transit', 'Livré', 'Déballé'];
	function stepOf(s: Status, unpacked: boolean): number {
		if (s === 'finished') return unpacked ? 4 : 2;
		if (s === 'extracting') return 3;
		if (s === 'downloading' || s === 'verifying') return 1;
		if (s === 'resolving' || s === 'waiting') return 0;
		return -1;
	}
	const current = $derived(file ? stepOf(file.status, file.unpacked) : -1);
	const p = $derived(file ? percent(file.received, file.size) : 0);

	function tone(s: Status): string {
		const t = statuses[s].tone;
		if (t === 'ok') return 'done';
		if (t === 'ko') return 'ko';
		if (t === 'notice') return 'warn';
		return isActive(s) ? 'now' : '';
	}
</script>

<svelte:head><title>{file ? `${file.number} · ${file.name}` : 'Colis'} · Fret</title></svelte:head>

<a class="crumb mono" href={resolve('/(app)')}>← Le quai</a>

{#if notFound}
	<section class="empty">
		<span class="stencil">Colis introuvable</span>
		<p>Le colis {id} n'est plus au quai : il a peut-être été retiré.</p>
	</section>
{:else if detail && file}
	<div class="ttl">
		<h1 class="stencil">Colis {file.number}</h1>
		<p>Envoi « {detail.package.name} » · {statuses[file.status].label}</p>
	</div>

	{#if error}<p class="alert" role="alert">{error}</p>{/if}

	<div class="det">
		<div class="left">
			<article class="lbl" class:ko={statuses[file.status].tone === 'ko'}>
				<div class="r1"><b>COLIS N° {file.number}</b><span>{file.hoster}</span></div>
				<div class="fn">{file.name || file.url}</div>
				<Stamp status={file.status} unpacked={file.unpacked} size={19} />
				<div class="grid">
					<div>
						<small>Transporteur</small>{file.hoster || '-'}{file.debrid
							? ` · via ${file.debrid}`
							: ''}
					</div>
					<div><small>Poids</small>{file.size >= 0 ? bytes(file.size) : 'inconnu'}</div>
					<div><small>Reçu</small>{bytes(file.received)} · {Math.floor(p)} %</div>
					<div>
						<small>{file.status === 'downloading' ? 'Débit · reste' : 'Tentatives'}</small>
						{file.status === 'downloading'
							? `${speed(file.speed)} · ${eta(file.size - file.received, file.speed)}`
							: file.attempts}
					</div>
					<div class="wide">
						<small>Entrepôt</small>entrepôt/{detail.package.dir
							? `${detail.package.dir}/`
							: ''}{file.name}
					</div>
				</div>
				<div class="track">
					{#each steps as step, i (step)}
						<span class:on={i <= current} class:cur={i === current}>
							<i
								style:--p={i < current
									? '100%'
									: i === current
										? i === 1
											? `${p}%`
											: '100%'
										: '0%'}
							></i>
							{step}
						</span>
					{/each}
				</div>
			</article>

			{#if file.error && file.error !== file.unpackError}
				<p class="alert"><b>Motif :</b> {file.error}</p>
			{/if}

			{#if file.unpackError}
				<form
					class="panel unpack"
					onsubmit={(e) => {
						e.preventDefault();
						retryUnpack();
					}}
				>
					<b>Déballage en attente</b>
					<span>{file.unpackError}</span>
					<div class="unpack-row">
						<label class="sr-only" for="unpack-pw">Mot de passe de l'archive</label>
						<input
							id="unpack-pw"
							class="input"
							type="password"
							autocomplete="off"
							placeholder="Mot de passe de l'archive"
							bind:value={unpackPassword}
						/>
						<button class="btn btn-primary" type="submit" disabled={busy}>Déballer</button>
					</div>
				</form>
			{/if}

			<div class="actions">
				{#if canResume(file.status)}
					<button class="btn btn-primary" type="button" onclick={resume} disabled={busy}>
						{file.status === 'paused' ? 'Débloquer' : 'Renvoyer au quai'}
					</button>
				{/if}
				{#if canPause(file.status)}
					<button class="btn btn-secondary" type="button" onclick={pause} disabled={busy}>
						Bloquer au quai
					</button>
				{/if}
				<button class="btn btn-danger" type="button" onclick={remove} disabled={busy}>
					{file.status === 'finished' ? 'Retirer du quai' : 'Supprimer'}
				</button>
			</div>

			<section class="panel pkg" aria-labelledby="pkg-title">
				<h2 class="caps" id="pkg-title">Envoi</h2>
				<b>{detail.package.name}</b>
				<div class="prio" role="radiogroup" aria-label="Priorité de l'envoi">
					{#each priorities as pr (pr.value)}
						<button
							type="button"
							role="radio"
							aria-checked={detail.package.priority === pr.value}
							disabled={busy}
							onclick={() => setPriority(pr.value)}>{pr.label}</button
						>
					{/each}
				</div>
				<div class="actions">
					<button class="btn btn-secondary" type="button" onclick={toFront} disabled={busy}>
						Passer en tête du quai
					</button>
					<button class="btn btn-ghost" type="button" onclick={pausePackage} disabled={busy}>
						Tout bloquer
					</button>
					<button class="btn btn-ghost" type="button" onclick={resumePackage} disabled={busy}>
						Tout débloquer
					</button>
					<button
						class="btn btn-ghost danger"
						type="button"
						onclick={removePackage}
						disabled={busy}
					>
						Supprimer l'envoi
					</button>
				</div>
			</section>
		</div>

		<div class="right">
			{#if detail.segments.length > 1 || (detail.segments.length && file.status === 'downloading')}
				<section class="segs" aria-labelledby="segs-title">
					<h2 id="segs-title">Segments · {detail.segments.length}</h2>
					{#each detail.segments as s (s.index)}
						{@const len = s.end >= 0 ? s.end - s.start + 1 : -1}
						<div class="seg">
							<span>Segment {s.index + 1}</span>
							<i style:--p="{len > 0 ? percent(s.received, len) : 0}%"></i>
							<span
								>{len > 0 ? `${Math.floor(percent(s.received, len))} %` : bytes(s.received)}</span
							>
						</div>
					{/each}
				</section>
			{/if}

			<section aria-labelledby="hist-title">
				<h2 class="stencil hist" id="hist-title">Historique de suivi</h2>
				<ol class="timeline">
					{#each [...detail.history].reverse() as ev, i (i)}
						<li class="ev {i === 0 ? tone(ev.status) || 'done' : 'done'}">
							<span class="t" title={dateTime(ev.at)}>{clockSeconds(ev.at)}</span>
							<span class="d" aria-hidden="true"></span>
							<div>
								<b>{ev.message}</b>
								{#if ev.message !== statuses[ev.status].label}<span
										>{statuses[ev.status].label}</span
									>{/if}
							</div>
						</li>
					{/each}
				</ol>
			</section>

			<p class="url mono">
				Lien d'origine :
				<!-- Lien externe vers le transporteur : resolve() ne concerne que les routes de Fret. -->
				<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
				<a href={file.url} rel="noreferrer noopener" target="_blank">{file.url}</a>
			</p>
		</div>
	</div>
{/if}

<style>
	.crumb {
		color: var(--text-2);
		text-decoration: none;
		margin-bottom: -12px;
	}
	.ttl h1 {
		margin: 0;
		font-size: clamp(40px, 5vw, 60px);
		line-height: 0.9;
	}
	.ttl p {
		margin: 6px 0 0;
		color: var(--text-2);
		font-size: 14px;
	}
	.empty {
		border: 2px dashed var(--line-2);
		padding: 32px 22px;
		text-align: center;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.empty .stencil {
		font-size: var(--fs-h2);
	}
	.empty p {
		margin: 0;
		color: var(--text-2);
	}
	.det {
		display: grid;
		grid-template-columns: 380px minmax(0, 1fr);
		gap: 28px;
		align-items: start;
	}
	.left,
	.right {
		display: flex;
		flex-direction: column;
		gap: 16px;
		min-width: 0;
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
		padding: 7px 12px;
		border-bottom: 2px solid var(--label-ink);
		font-family: var(--font-mono);
		font-size: 12px;
	}
	.lbl .fn {
		padding: 10px 110px 18px 12px;
		font-weight: 700;
		font-size: 17px;
		line-height: 1.15;
		word-break: break-all;
	}
	.lbl.ko .fn {
		opacity: 0.45;
		text-decoration: line-through;
	}
	.lbl :global(.stamp) {
		position: absolute;
		right: 10px;
		top: 44px;
		background: rgb(244 243 236 / 0.9);
		transform: rotate(-8deg);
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
	.track span.on {
		color: #111213;
	}
	.track i {
		height: 6px;
		background: #dddbd2;
		display: block;
		position: relative;
		overflow: hidden;
	}
	.track i::after {
		content: '';
		position: absolute;
		inset: 0;
		width: var(--p, 0%);
		background: #111213;
		transition: width 0.25s linear;
	}
	.track span.cur i::after {
		background: #ffc400;
	}
	.unpack {
		display: flex;
		flex-direction: column;
		gap: 8px;
		padding: 14px;
		border-left: 4px solid var(--warn);
	}
	.unpack span {
		font-size: 13px;
		color: var(--text-2);
	}
	.unpack-row {
		display: flex;
		gap: 8px;
	}
	.unpack-row .input {
		flex: 1;
		min-width: 0;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
	}
	.pkg {
		display: flex;
		flex-direction: column;
		gap: 10px;
		padding: 16px;
	}
	.pkg h2 {
		margin: 0;
	}
	.prio {
		display: flex;
		gap: 4px;
	}
	.prio button {
		font: 600 13px var(--font-body);
		background: transparent;
		color: var(--text-2);
		border: 1px solid var(--line-2);
		border-radius: var(--r);
		padding: 6px 10px;
		cursor: pointer;
	}
	.prio button[aria-checked='true'] {
		background: var(--accent);
		color: var(--accent-ink);
		border-color: var(--accent);
	}
	.danger {
		color: var(--err);
	}
	.segs {
		display: flex;
		flex-direction: column;
		gap: 8px;
		background: var(--surface);
		border: 1px solid var(--line);
		padding: 14px;
	}
	.segs h2 {
		margin: 0;
		font-family: var(--font-mono);
		font-size: 11px;
		text-transform: uppercase;
		letter-spacing: 0.1em;
		color: var(--text-2);
		font-weight: 500;
	}
	.seg {
		display: grid;
		grid-template-columns: 90px minmax(0, 1fr) 80px;
		gap: 10px;
		align-items: center;
		font-family: var(--font-mono);
		font-size: 12px;
	}
	.seg i {
		height: 10px;
		background: var(--surface-3);
		position: relative;
		display: block;
	}
	.seg i::after {
		content: '';
		position: absolute;
		inset: 0;
		width: var(--p);
		background: repeating-linear-gradient(90deg, var(--accent) 0 6px, #d9a700 6px 8px);
		transition: width 0.5s linear;
	}
	.seg span:last-child {
		text-align: right;
		color: var(--text-2);
	}
	.hist {
		margin: 0 0 12px;
		font-size: var(--fs-h2);
	}
	.timeline {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
	}
	.ev {
		display: grid;
		grid-template-columns: 70px 22px minmax(0, 1fr);
		gap: 10px;
		padding-bottom: 16px;
		position: relative;
	}
	.ev .t {
		font-family: var(--font-mono);
		font-size: 12px;
		color: var(--text-2);
		padding-top: 2px;
	}
	.ev .d {
		width: 14px;
		height: 14px;
		border: 3px solid var(--text-3);
		background: var(--bg);
		margin-top: 3px;
		position: relative;
		z-index: 1;
	}
	.ev::before {
		content: '';
		position: absolute;
		left: 86px;
		top: 10px;
		bottom: -4px;
		width: 2px;
		background: var(--line-2);
	}
	.ev:last-child::before {
		display: none;
	}
	.ev.done .d {
		background: var(--text);
		border-color: var(--text);
	}
	.ev.now .d {
		background: var(--accent);
		border-color: var(--accent);
	}
	.ev.ko .d {
		background: var(--err);
		border-color: var(--err);
	}
	.ev.warn .d {
		background: var(--warn);
		border-color: var(--warn);
	}
	.ev b {
		display: block;
		font-size: 15px;
	}
	.ev div span {
		font-size: 13px;
		color: var(--text-2);
	}
	.url {
		color: var(--text-3);
		overflow-wrap: anywhere;
		margin: 0;
	}
	.url a {
		color: var(--text-2);
	}
	@media (max-width: 900px) {
		.det {
			grid-template-columns: minmax(0, 1fr);
		}
	}
</style>
