<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import {
		api,
		ApiError,
		type FileView,
		type PackageView,
		type Stock,
		type WarehousePage
	} from '#lib/api.ts';
	import { bytes, day, NONE } from '#lib/format.ts';
	import { errorMessage } from '#lib/errors.ts';
	import { live } from '#lib/live.svelte.ts';
	import { queue } from '#lib/queue.svelte.ts';
	import { t, type Key } from '#lib/i18n/index.svelte.ts';
	import { carrierList, carrierTitle } from '#lib/carriers.svelte.ts';
	import ScreenTitle from '#lib/components/ScreenTitle.svelte';
	import Stamp from '#lib/components/Stamp.svelte';

	// The warehouse: stock (disk, stored, this week, heaviest folders) and the register of the
	// shipments stored away from the dock, with search and actions.

	const PAGE = 20;
	const message = (err: unknown) =>
		err instanceof ApiError ? errorMessage(err) : t('error.generic');

	// ---------- Stock ----------
	let stock = $state<Stock | null>(null);
	async function loadStock() {
		try {
			stock = await api.get<Stock>('/warehouse/stock');
		} catch {
			stock = null; // the register still works without the stock
		}
	}
	const used = $derived(stock?.disk ? stock.disk.total - stock.disk.free : 0);
	const usedPct = $derived(stock?.disk?.total ? (used / stock.disk.total) * 100 : 0);
	const heaviest = $derived(Math.max(1, ...(stock?.dirs ?? []).map((d) => d.bytes)));
	const dirLabel = (dir: string) => (dir ? `${dir}/` : t('warehouse.root'));

	// ---------- Register ----------
	type Period = '7d' | '30d' | 'all';
	const periods: Period[] = ['7d', '30d', 'all'];
	let text = $state(page.url.searchParams.get('q') ?? '');
	let carrier = $state('');
	let period = $state<Period>('all');
	let items = $state<PackageView[]>([]);
	let total = $state(0);
	let loading = $state(false);
	let loaded = $state(false);
	let error = $state('');
	let seq = 0;

	const filtered = $derived(text.trim() !== '' || carrier !== '' || period !== 'all');

	async function load(append = false) {
		const mine = ++seq;
		loading = true;
		error = '';
		const params = new URLSearchParams({
			q: text.trim(),
			carrier,
			period,
			offset: String(append ? items.length : 0),
			limit: String(append ? PAGE : Math.max(PAGE, items.length))
		});
		try {
			const res = await api.get<WarehousePage>(`/warehouse?${params}`);
			if (mine !== seq) return; // a newer search answered first
			items = append ? [...items, ...res.packages] : res.packages;
			total = res.total;
		} catch (err) {
			if (mine === seq) error = message(err);
		} finally {
			if (mine === seq) {
				loading = false;
				loaded = true;
			}
		}
	}

	// Searching waits for a pause in typing; filters apply at once. A ?q= in the address (link from a
	// parcel) starts the search.
	let timer: ReturnType<typeof setTimeout> | undefined;
	function onSearch() {
		clearTimeout(timer);
		timer = setTimeout(() => {
			items = [];
			load();
		}, 300);
	}
	function setFilter(fn: () => void) {
		fn();
		items = [];
		load();
	}

	onMount(() => {
		load();
		loadStock();
		// A shipment stored meanwhile (automatically or from the dock) appears at the top.
		const stops = [
			live.on('package.stored', () => {
				load();
				loadStock();
			}),
			live.on('hello', () => load())
		];
		return () => stops.forEach((s) => s());
	});

	// ---------- A shipment ----------
	let open = $state<Record<number, boolean>>({});
	let busy = $state<Record<number, boolean>>({});
	let rowError = $state<Record<number, string>>({});
	let passwords = $state<Record<number, string>>({});

	const weight = (p: PackageView) =>
		p.files.reduce((n, f) => (f.status === 'finished' && f.size > 0 ? n + f.size : n), 0);
	const carriers = (p: PackageView) =>
		[...new Set(p.files.map((f) => carrierTitle(f.hoster)).filter(Boolean))].join(', ');

	// Parcels grouped by folder of the consignment tree, the shipment root first.
	function tree(p: PackageView): [string, FileView[]][] {
		const groups: Record<string, FileView[]> = {};
		for (const f of p.files) (groups[f.subdir] ??= []).push(f);
		return Object.entries(groups).sort(([a], [b]) => a.localeCompare(b));
	}

	const archiveRe = /\.(zip|rar|7z)$|\.7z\.\d{3}$|\.r\d{2}$|\.part0*1\.rar$/i;
	const unpackFailed = (p: PackageView) => p.files.some((f) => f.unpackError);
	const canUnpack = (p: PackageView) =>
		p.files.some(
			(f) => f.status === 'finished' && (f.unpackError || (!f.unpacked && archiveRe.test(f.name)))
		);

	async function act(p: PackageView, fn: () => Promise<unknown>, after: 'reload' | 'drop') {
		busy[p.id] = true;
		rowError[p.id] = '';
		try {
			await fn();
			if (after === 'drop') {
				items = items.filter((x) => x.id !== p.id);
				total = Math.max(0, total - 1);
				loadStock();
			} else {
				await load();
			}
		} catch (err) {
			rowError[p.id] = message(err);
		} finally {
			busy[p.id] = false;
		}
	}

	function unpackAgain(p: PackageView, e: SubmitEvent) {
		e.preventDefault();
		const pw = passwords[p.id]?.trim();
		act(p, () => api.post(`/packages/${p.id}/unpack`, pw ? { password: pw } : undefined), 'reload');
	}
	function removeFromRegister(p: PackageView) {
		if (!confirm(t('warehouse.removeConfirm', { name: p.name }))) return;
		act(p, () => api.delete(`/packages/${p.id}`), 'drop');
	}
	function deleteFiles(p: PackageView) {
		if (!confirm(t('warehouse.deleteConfirm', { name: p.name, weight: bytes(weight(p)) }))) return;
		act(p, () => api.delete(`/packages/${p.id}?files=true`), 'drop');
	}

	const storeAfter = $derived(queue.state?.settings.storeAfter);
</script>

<svelte:head><title>{t('nav.warehouse')} · Fret</title></svelte:head>

<ScreenTitle title={t('nav.warehouse')} subtitle={t('warehouse.subtitle')} />

<!-- Stock -->
{#if stock}
	<section class="stock" aria-label={t('warehouse.stock')}>
		<div class="tile disk">
			<small>{t('warehouse.disk')}</small>
			{#if stock.disk}
				<b class="stencil">{bytes(stock.disk.free)}</b>
				<span>{t('warehouse.freeOf', { total: bytes(stock.disk.total) })}</span>
				<div
					class="bar"
					role="meter"
					aria-label={t('warehouse.used')}
					aria-valuenow={Math.round(usedPct)}
					aria-valuemin={0}
					aria-valuemax={100}
				>
					<i style:width="{usedPct}%"></i>
				</div>
			{:else}
				<b class="stencil">{NONE}</b>
				<span>{t('warehouse.diskUnknown')}</span>
			{/if}
			<span class="mono path">{stock.root}</span>
		</div>
		<div class="tile">
			<small>{t('warehouse.stored')}</small>
			<b class="stencil">{stock.stored.shipments ?? 0}</b>
			<span
				>{t('warehouse.shipmentsWord', { n: stock.stored.shipments ?? 0 })} · {t('dock.parcels', {
					n: stock.stored.parcels
				})} · {bytes(stock.stored.bytes)}</span
			>
		</div>
		<div class="tile">
			<small>{t('warehouse.week')}</small>
			<b class="stencil">{stock.week.parcels}</b>
			<span
				>{t('warehouse.parcelsDelivered', { n: stock.week.parcels })} · {bytes(
					stock.week.bytes
				)}</span
			>
		</div>
		{#if stock.dirs.length}
			<div class="tile dirs">
				<small>{t('warehouse.folders')}</small>
				<ul>
					{#each stock.dirs as d (d.dir)}
						<li>
							<span class="mono">{dirLabel(d.dir)}</span>
							<i style:--w="{(d.bytes / heaviest) * 100}%"></i>
							<span class="mono">{bytes(d.bytes)}</span>
						</li>
					{/each}
				</ul>
			</div>
		{/if}
	</section>
{/if}

<!-- Register -->
<section class="register" aria-labelledby="reg-title">
	<h2 class="stencil" id="reg-title">
		{t('warehouse.register')}
		<span>{loaded ? t('warehouse.count', { n: total }) : ''}</span>
	</h2>

	<div class="filters">
		<label class="sr-only" for="wh-q">{t('warehouse.search')}</label>
		<input
			id="wh-q"
			class="input"
			type="search"
			placeholder={t('warehouse.searchPlaceholder')}
			bind:value={text}
			oninput={onSearch}
		/>
		<label class="sr-only" for="wh-carrier">{t('label.carrier')}</label>
		<select
			id="wh-carrier"
			class="input"
			value={carrier}
			onchange={(e) => setFilter(() => (carrier = e.currentTarget.value))}
		>
			<option value="">{t('warehouse.allCarriers')}</option>
			{#each carrierList() as c (c.name)}
				<option value={c.name}>{c.title}</option>
			{/each}
		</select>
		<div class="periods" role="radiogroup" aria-label={t('warehouse.period')}>
			{#each periods as p (p)}
				<button
					type="button"
					role="radio"
					aria-checked={period === p}
					onclick={() => setFilter(() => (period = p))}>{t(`warehouse.period.${p}` as Key)}</button
				>
			{/each}
		</div>
	</div>

	{#if error}<p class="alert" role="alert">{error}</p>{/if}

	{#each items as p (p.id)}
		<article class="shp" aria-labelledby="shp-{p.id}">
			<div class="head">
				<div class="id">
					<b id="shp-{p.id}">{p.name}</b>
					<span class="mono"
						>{t('shipment.warehousePrefix')}{p.dir ? `${p.dir}/` : ''} · {t('warehouse.storedOn', {
							date: p.storedAt ? day(p.storedAt) : NONE
						})}</span
					>
					<span
						>{t('dock.parcels', { n: p.files.length })} · {bytes(weight(p))}{carriers(p)
							? ` · ${carriers(p)}`
							: ''}</span
					>
				</div>
				<div class="actions">
					<button
						class="btn btn-ghost"
						type="button"
						aria-expanded={!!open[p.id]}
						aria-controls="files-{p.id}"
						onclick={() => (open[p.id] = !open[p.id])}
						>{open[p.id] ? t('warehouse.hideParcels') : t('warehouse.showParcels')}</button
					>
					<button
						class="btn btn-ghost"
						type="button"
						disabled={busy[p.id]}
						onclick={() => removeFromRegister(p)}>{t('warehouse.remove')}</button
					>
					<button
						class="btn btn-ghost danger"
						type="button"
						disabled={busy[p.id]}
						onclick={() => deleteFiles(p)}>{t('warehouse.deleteFiles')}</button
					>
				</div>
			</div>

			{#if canUnpack(p)}
				<form class="unpack" onsubmit={(e) => unpackAgain(p, e)}>
					{#if unpackFailed(p)}
						<span class="ko">{p.files.find((f) => f.unpackError)?.unpackError}</span>
						<label class="sr-only" for="pw-{p.id}">{t('common.password')}</label>
						<input
							id="pw-{p.id}"
							class="input"
							type="password"
							autocomplete="off"
							placeholder={t('warehouse.passwordOptional')}
							bind:value={passwords[p.id]}
						/>
					{:else}
						<span>{t('warehouse.notUnpacked')}</span>
					{/if}
					<button class="btn btn-secondary" type="submit" disabled={busy[p.id]}
						>{t('warehouse.unpackAgain')}</button
					>
				</form>
			{/if}
			{#if rowError[p.id]}<p class="alert" role="alert">{rowError[p.id]}</p>{/if}

			{#if open[p.id]}
				<div class="files" id="files-{p.id}">
					{#each tree(p) as [dir, files] (dir)}
						{#if dir}<div class="dir mono">{dir}/</div>{/if}
						<ul class:nested={!!dir}>
							{#each files as f (f.id)}
								<li>
									<a class="mono" href={resolve('/(app)/parcels/[id]', { id: f.number })}
										>{f.number}</a
									>
									<span class="fn">{f.name || f.url}</span>
									<span class="mono">{f.size >= 0 ? bytes(f.size) : NONE}</span>
									<Stamp status={f.status} unpacked={f.unpacked} size={12} />
								</li>
							{/each}
						</ul>
					{/each}
				</div>
			{/if}
		</article>
	{:else}
		{#if loaded && !loading}
			<div class="empty">
				{#if filtered}
					<b class="stencil">{t('warehouse.noMatch')}</b>
					<p>{t('warehouse.noMatchHint')}</p>
				{:else}
					<b class="stencil">{t('warehouse.empty')}</b>
					<p>
						{storeAfter
							? t('warehouse.emptyHint', { n: storeAfter })
							: t('warehouse.emptyHintManual')}
					</p>
				{/if}
			</div>
		{/if}
	{/each}

	{#if items.length < total}
		<div class="more">
			<button class="btn btn-secondary" type="button" disabled={loading} onclick={() => load(true)}
				>{t('warehouse.more', { n: total - items.length })}</button
			>
		</div>
	{/if}
</section>

<style>
	/* Stock */
	.stock {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 12px;
		margin-bottom: 34px;
	}
	.tile {
		background: var(--surface);
		border: 1px solid var(--line);
		padding: 14px;
		display: flex;
		flex-direction: column;
		gap: 4px;
		min-width: 0;
	}
	.tile small {
		font-family: var(--font-mono);
		font-size: 11px;
		text-transform: uppercase;
		letter-spacing: 0.08em;
		color: var(--text-2);
	}
	.tile b {
		font-size: 40px;
		line-height: 1;
		font-weight: 900;
	}
	.tile span {
		font-size: 13px;
		color: var(--text-2);
	}
	.tile .path {
		font-size: 12px;
		overflow-wrap: anywhere;
	}
	.bar {
		height: 8px;
		background: var(--accent-soft);
		margin: 6px 0 2px;
	}
	.bar i {
		display: block;
		height: 100%;
		background: var(--accent);
	}
	.dirs {
		grid-column: 1 / -1;
	}
	.dirs ul {
		list-style: none;
		margin: 4px 0 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 6px;
	}
	.dirs li {
		display: grid;
		grid-template-columns: minmax(0, 220px) minmax(0, 1fr) auto;
		gap: 12px;
		align-items: center;
		font-size: 13px;
	}
	.dirs li span:first-child {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.dirs li i {
		display: block;
		height: 8px;
		width: var(--w);
		min-width: 2px;
		background: repeating-linear-gradient(-45deg, var(--accent) 0 4px, transparent 4px 8px);
	}

	/* Register */
	h2 {
		margin: 0 0 12px;
		font-size: var(--fs-h2);
		line-height: 1;
		display: flex;
		justify-content: space-between;
		align-items: baseline;
		gap: 10px;
		flex-wrap: wrap;
		padding-bottom: 8px;
		border-bottom: 3px solid var(--text);
	}
	h2 span {
		font-family: var(--font-mono);
		font-size: 12px;
		font-weight: 400;
		color: var(--text-2);
		text-transform: none;
	}
	.filters {
		display: flex;
		gap: 8px;
		flex-wrap: wrap;
		margin-bottom: 14px;
	}
	.filters input {
		flex: 1 1 260px;
		min-width: 0;
	}
	.filters select {
		flex: 0 1 200px;
		width: auto;
	}
	.periods {
		display: flex;
		border: 1px solid var(--line-2);
	}
	.periods button {
		font: 600 13px var(--font-body);
		padding: 0 12px;
		min-height: 38px;
		border: 0;
		background: var(--surface);
		color: var(--text-2);
		cursor: pointer;
	}
	.periods button[aria-checked='true'] {
		background: var(--accent);
		color: var(--accent-ink);
	}

	.shp {
		background: var(--label);
		color: var(--label-ink);
		border: 1px solid var(--label-line);
		border-left: 6px solid var(--ok);
		padding: 12px 14px;
		margin-bottom: 10px;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.head {
		display: flex;
		justify-content: space-between;
		gap: 12px;
		flex-wrap: wrap;
		align-items: flex-start;
	}
	.id {
		display: flex;
		flex-direction: column;
		gap: 2px;
		min-width: 0;
	}
	.id b {
		font-size: var(--fs-h3);
		overflow-wrap: anywhere;
	}
	.id span {
		font-size: 13px;
		color: var(--label-2);
	}
	.id .mono {
		font-size: 12px;
		overflow-wrap: anywhere;
	}
	.actions {
		display: flex;
		gap: 4px;
		flex-wrap: wrap;
	}
	.shp .btn-ghost,
	.shp .btn-secondary {
		color: var(--label-ink);
		border-color: var(--label-line);
	}
	.shp .danger {
		color: #b42a17;
	}
	.unpack {
		display: flex;
		gap: 8px;
		align-items: center;
		flex-wrap: wrap;
		font-size: 13px;
		border-top: 1px dashed var(--label-line);
		padding-top: 8px;
	}
	.unpack .ko {
		color: #b42a17;
	}
	.unpack .input {
		width: 200px;
		background: #fff;
		color: var(--label-ink);
		border-color: var(--label-line);
	}
	.files {
		border-top: 1px solid var(--label-ink);
		padding-top: 6px;
	}
	.files ul {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.files ul.nested {
		padding-left: 16px;
		border-left: 2px solid var(--label-line);
		margin-left: 4px;
	}
	.files li {
		display: grid;
		grid-template-columns: 80px minmax(0, 1fr) auto auto;
		gap: 10px;
		align-items: center;
		padding: 4px 0;
		border-bottom: 1px solid var(--label-line);
		font-size: 13px;
	}
	.files li a {
		color: var(--label-ink);
		font-weight: 700;
		font-size: 12px;
	}
	.files .fn {
		overflow-wrap: anywhere;
	}
	.files .dir {
		font-size: 12px;
		color: var(--label-2);
		margin-top: 8px;
	}
	.empty {
		border: 1px dashed var(--line-2);
		padding: 28px;
		text-align: center;
		color: var(--text-2);
	}
	.empty b {
		display: block;
		font-size: 30px;
		color: var(--text);
		margin-bottom: 6px;
	}
	.empty p {
		margin: 0;
	}
	.more {
		display: flex;
		justify-content: center;
		margin-top: 6px;
	}
	@media (max-width: 760px) {
		.stock {
			grid-template-columns: minmax(0, 1fr);
		}
		.dirs li {
			grid-template-columns: minmax(0, 1fr) auto;
		}
		.dirs li i {
			grid-column: 1 / -1;
			grid-row: 2;
		}
		.files li {
			grid-template-columns: 70px minmax(0, 1fr);
		}
	}
</style>
