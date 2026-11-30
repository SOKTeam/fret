<script lang="ts">
	import type { FileView } from '#lib/api.ts';
	import { bytes, eta, pct, percent } from '#lib/format.ts';
	import { statusLabel } from '#lib/statuses.ts';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { carrierTitle } from '#lib/carriers.svelte.ts';

	// A dock door, as a row of the dock list (the row of ParcelCard): its number where a parcel
	// shows its label, the parcel being carried, how far it is (a yellow hairline under the row).
	// A free door is a row too, faint, so every door keeps its place. Selecting an occupied door
	// shows its parcel in the scene.
	let {
		index,
		file,
		selected = false,
		onselect
	}: { index: number; file?: FileView; selected?: boolean; onselect?: () => void } = $props();

	const num = $derived(String(index).padStart(2, '0'));
	const p = $derived(file ? percent(file.received, file.size) : 0);
	const sub = $derived(
		file
			? [file.number, carrierTitle(file.hoster), file.size > 0 ? bytes(file.size) : '']
					.filter(Boolean)
					.join(' · ')
			: ''
	);
	const state = $derived(
		!file ? '' : file.status === 'downloading' && file.size > 0 ? pct(p) : statusLabel(file.status)
	);
	const info = $derived(
		file?.status === 'downloading' ? eta(file.size - file.received, file.speed) : ''
	);
</script>

{#if file}
	<button class="row" class:selected type="button" aria-pressed={selected} onclick={onselect}>
		<span class="num mono" aria-label={t('scene.door', { n: num })}>{num}</span>
		<span class="main">
			<span class="name">{file.name || file.number}</span>
			<span class="mono sub">{sub}</span>
		</span>
		<span class="state">
			<span class="mono now">{state}</span>
			{#if info}<span class="mono info">{info}</span>{/if}
		</span>
		{#if file.size > 0}
			<span
				class="hair"
				role="progressbar"
				aria-valuenow={Math.round(p)}
				aria-valuemin={0}
				aria-valuemax={100}><i style:width="{p}%"></i></span
			>
		{/if}
	</button>
{:else}
	<div class="row free">
		<span class="num mono" aria-label={t('scene.door', { n: num })}>{num}</span>
		<span class="main">
			<span class="name">{t('door.free').toLowerCase()}</span>
			<span class="mono sub">{t('door.waiting')}</span>
		</span>
	</div>
{/if}

<style>
	.row {
		position: relative;
		width: 100%;
		display: flex;
		align-items: center;
		gap: 16px;
		text-align: left;
		border: 0;
		border-radius: var(--r-key);
		padding: 10px 14px;
		background: transparent;
		font: inherit;
		color: inherit;
	}
	button.row {
		cursor: pointer;
	}
	button.row:hover {
		background: color-mix(in srgb, var(--surface-2) 60%, transparent);
	}
	.row.selected {
		background: var(--surface-2);
		box-shadow: inset 0 1px 0 var(--line);
	}
	/* The door number stands where a parcel row shows its small label (30px). */
	.num {
		width: 30px;
		flex: none;
		text-align: center;
		font-size: 17px;
		line-height: 40px;
		font-weight: 500;
		color: var(--text-3);
	}
	.selected .num {
		color: var(--accent-text);
	}
	.main {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 3px;
	}
	.name {
		font-size: 17px;
		line-height: 22px;
		font-weight: 600;
		letter-spacing: -0.02em;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.sub {
		font-size: 12px;
		line-height: 16px;
		color: var(--text-3);
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.free .name {
		color: var(--text-3);
		font-weight: 500;
	}
	.state {
		flex: none;
		display: flex;
		flex-direction: column;
		align-items: flex-end;
		gap: 2px;
	}
	.now {
		font-size: 13px;
	}
	.info {
		font-size: 12px;
		color: var(--text-3);
	}
	/* How far the parcel is: a hairline under the text of the row. */
	.hair {
		position: absolute;
		left: 60px;
		right: 14px;
		bottom: 4px;
		height: 2px;
		border-radius: 2px;
		background: var(--track);
	}
	.hair i {
		display: block;
		height: 2px;
		border-radius: 2px;
		background: var(--accent);
	}
</style>
