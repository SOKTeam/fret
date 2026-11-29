<script lang="ts">
	import { onDestroy } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import {
		api,
		ApiError,
		storable,
		type FileDetail,
		type FileView,
		type ProgressEvent
	} from '#lib/api.ts';
	import { queue } from '#lib/queue.svelte.ts';
	import {
		bytes,
		clockSeconds,
		dateTime,
		day,
		eta,
		NONE,
		pct,
		percent,
		speed
	} from '#lib/format.ts';
	import { live } from '#lib/live.svelte.ts';
	import {
		canPause,
		canResume,
		isActive,
		priorityIds,
		priorityLabel,
		statusLabel,
		toneOf,
		type Priority,
		type Status
	} from '#lib/statuses.ts';
	import { errorMessage } from '#lib/errors.ts';
	import { clock } from '#lib/format.ts';
	import { i18n, t } from '#lib/i18n/index.svelte.ts';
	import { carrierTitle } from '#lib/carriers.svelte.ts';
	import type { EventView } from '#lib/api.ts';
	import Stamp from '#lib/components/Stamp.svelte';
	import Barcode from '#lib/components/Barcode.svelte';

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
			else error = err instanceof ApiError ? errorMessage(err) : t('error.generic');
		}
	}

	// Reload when the URL changes, then live tracking.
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
	// Segments are not in the stream: re-read them every second during transit.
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
			error = err instanceof ApiError ? errorMessage(err) : t('error.generic');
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
				? t('parcel.removeDelivered', { number: file.number })
				: t('parcel.removeConfirm', { number: file.number });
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
	// The shipment as the dock knows it (with all its parcels): can it go to the warehouse?
	const canStore = $derived.by(() => {
		const p = queue.packages.find((x) => x.id === detail?.package.id);
		return p ? storable(p) : false;
	});
	const storePackage = () => act(() => api.post(`/packages/${detail!.package.id}/store`));
	async function removePackage() {
		if (!detail) return;
		if (!confirm(t('package.removeConfirm', { name: detail.package.name }))) return;
		await act(() => api.delete(`/packages/${detail!.package.id}`));
		await goto(resolve('/(app)'));
	}

	// Tracking: Picked up → In transit → Delivered → Unpacked.
	const steps = $derived([
		t('track.taken'),
		t('track.transit'),
		t('track.delivered'),
		t('track.unpacked')
	]);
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
		const k = toneOf(s);
		if (k === 'ok') return 'done';
		if (k === 'ko') return 'ko';
		if (k === 'notice') return 'warn';
		return isActive(s) ? 'now' : '';
	}

	// History step in the chosen language; the server's English message as fallback.
	function eventText(ev: EventView): string {
		const key = `history.${ev.code}`;
		if (!ev.code || !i18n.has(key)) return ev.message;
		const args: Record<string, string> = { ...ev.args };
		for (const k of ['until', 'at']) if (args[k]) args[k] = clock(args[k]);
		return t(key, args);
	}
</script>

<svelte:head
	><title>{file ? `${file.number} · ${file.name}` : t('parcel.title')} · Fret</title></svelte:head
>

<a class="crumb mono" href={resolve('/(app)')}>← {t('nav.dock')}</a>

{#if notFound}
	<section class="empty">
		<span class="display">{t('parcel.notFound')}</span>
		<p>{t('parcel.notFoundHint', { number: id })}</p>
	</section>
{:else if detail && file}
	<div class="ttl">
		<h1 class="display">{t('parcel.title')} {file.number}</h1>
		<p>
			{t('parcel.inShipment', { name: detail.package.name })} · {file.unpacked
				? t('status.unpacked')
				: statusLabel(file.status)}
		</p>
	</div>

	{#if error}<p class="alert" role="alert">{error}</p>{/if}

	<div class="det">
		<div class="left">
			<article class="lbl" class:ko={toneOf(file.status) === 'ko'}>
				<div class="r1">
					<b>{t('parcel.labelHead', { number: file.number })}</b><span
						>{carrierTitle(file.hoster)}</span
					>
				</div>
				<div class="fn">{file.name || file.url}</div>
				<div class="bcw"><Barcode value={file.number} /></div>
				<Stamp status={file.status} unpacked={file.unpacked} size={19} />
				<div class="grid">
					<div>
						<small>{t('label.carrier')}</small>{file.hoster
							? carrierTitle(file.hoster)
							: NONE}{file.debrid ? ` · ${t('parcel.via', { name: file.debrid })}` : ''}
					</div>
					<div>
						<small>{t('label.weight')}</small>{file.size >= 0
							? bytes(file.size)
							: t('common.unknown')}
					</div>
					<div><small>{t('parcel.received')}</small>{bytes(file.received)} · {pct(p)}</div>
					<div>
						<small
							>{file.status === 'downloading' ? t('parcel.rateLeft') : t('parcel.attempts')}</small
						>
						{file.status === 'downloading'
							? `${speed(file.speed)} · ${eta(file.size - file.received, file.speed)}`
							: file.attempts}
					</div>
					<div class="wide">
						<small>{t('label.warehouse')}</small>{t('shipment.warehousePrefix')}{detail.package.dir
							? `${detail.package.dir}/`
							: ''}{file.subdir ? `${file.subdir}/` : ''}{file.name}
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
				<p class="alert"><b>{t('parcel.reason')}</b> {file.error}</p>
			{/if}

			{#if file.unpackError}
				<form
					class="panel unpack"
					onsubmit={(e) => {
						e.preventDefault();
						retryUnpack();
					}}
				>
					<b>{t('parcel.unpackPending')}</b>
					<span>{file.unpackError}</span>
					<div class="unpack-row">
						<label class="sr-only" for="unpack-pw">{t('parcel.archivePassword')}</label>
						<input
							id="unpack-pw"
							class="input"
							type="password"
							autocomplete="off"
							placeholder={t('parcel.archivePassword')}
							bind:value={unpackPassword}
						/>
						<button class="btn btn-primary" type="submit" disabled={busy}
							>{t('parcel.unpack')}</button
						>
					</div>
				</form>
			{/if}

			<div class="actions">
				{#if canResume(file.status)}
					<button class="btn btn-primary" type="button" onclick={resume} disabled={busy}>
						{file.status === 'paused' ? t('parcel.unblock') : t('parcel.resend')}
					</button>
				{/if}
				{#if canPause(file.status)}
					<button class="btn btn-secondary" type="button" onclick={pause} disabled={busy}>
						{t('parcel.block')}
					</button>
				{/if}
				<button class="btn btn-danger" type="button" onclick={remove} disabled={busy}>
					{file.status === 'finished' ? t('parcel.removeFromDock') : t('common.delete')}
				</button>
			</div>

			<section class="panel pkg" aria-labelledby="pkg-title">
				<h2 class="caps" id="pkg-title">{t('package.title')}</h2>
				<b>{detail.package.name}</b>
				{#if detail.package.storedAt}
					<p class="stored">
						{t('package.storedOn', { date: day(detail.package.storedAt) })}
						<a href="{resolve('/(app)/warehouse')}?q={encodeURIComponent(detail.package.name)}"
							>{t('package.seeInWarehouse')}</a
						>
					</p>
				{:else}
					<div class="prio" role="radiogroup" aria-label={t('label.priority')}>
						{#each priorityIds as pr (pr)}
							<button
								type="button"
								role="radio"
								aria-checked={detail.package.priority === pr}
								disabled={busy}
								onclick={() => setPriority(pr)}>{priorityLabel(pr)}</button
							>
						{/each}
					</div>
					<div class="actions">
						{#if canStore}
							<button
								class="btn btn-secondary"
								type="button"
								onclick={storePackage}
								disabled={busy}
							>
								{t('package.store')}
							</button>
						{/if}
						<button class="btn btn-secondary" type="button" onclick={toFront} disabled={busy}>
							{t('package.toFront')}
						</button>
						<button class="btn btn-ghost" type="button" onclick={pausePackage} disabled={busy}>
							{t('package.blockAll')}
						</button>
						<button class="btn btn-ghost" type="button" onclick={resumePackage} disabled={busy}>
							{t('package.unblockAll')}
						</button>
						<button
							class="btn btn-ghost danger"
							type="button"
							onclick={removePackage}
							disabled={busy}
						>
							{t('package.remove')}
						</button>
					</div>
				{/if}
			</section>
		</div>

		<div class="right">
			{#if detail.segments.length > 1 || (detail.segments.length && file.status === 'downloading')}
				<section class="segs" aria-labelledby="segs-title">
					<h2 id="segs-title">{t('parcel.segments')} · {detail.segments.length}</h2>
					{#each detail.segments as s (s.index)}
						{@const len = s.end >= 0 ? s.end - s.start + 1 : -1}
						<div class="seg">
							<span>{t('parcel.segment', { n: s.index + 1 })}</span>
							<i style:--p="{len > 0 ? percent(s.received, len) : 0}%"></i>
							<span>{len > 0 ? pct(percent(s.received, len)) : bytes(s.received)}</span>
						</div>
					{/each}
				</section>
			{/if}

			<section aria-labelledby="hist-title">
				<h2 class="display hist" id="hist-title">{t('parcel.history')}</h2>
				<ol class="timeline">
					{#each [...detail.history].reverse() as ev, i (i)}
						<li class="ev {i === 0 ? tone(ev.status) || 'done' : 'done'}">
							<span class="t" title={dateTime(ev.at)}>{clockSeconds(ev.at)}</span>
							<span class="d" aria-hidden="true"></span>
							<div>
								<b>{eventText(ev)}</b>
								{#if eventText(ev) !== statusLabel(ev.status)}<span>{statusLabel(ev.status)}</span
									>{/if}
							</div>
						</li>
					{/each}
				</ol>
			</section>

			<p class="url mono">
				{t('parcel.origin')}
				<!-- External link to the carrier: resolve() only applies to Fret's routes. -->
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
	.empty .display {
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
	.bcw {
		padding: 0 12px 2px;
		margin-top: -10px;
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
	.stored {
		margin: 0;
		font-size: 14px;
		color: var(--text-2);
	}
	.stored a {
		color: var(--accent-text);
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
