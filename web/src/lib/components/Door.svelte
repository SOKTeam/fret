<script lang="ts">
	import type { FileView } from '#lib/api.ts';
	import { eta, pct, percent, speed } from '#lib/format.ts';
	import { statusLabel } from '#lib/statuses.ts';
	import { t } from '#lib/i18n/index.svelte.ts';

	// Dock door: free, or occupied by a parcel being loaded. Selecting it shows the parcel in the scene.
	let {
		index,
		file,
		selected = false,
		onselect
	}: { index: number; file?: FileView; selected?: boolean; onselect?: () => void } = $props();

	const p = $derived(file ? percent(file.received, file.size) : 0);
	const line = $derived.by(() => {
		if (!file) return t('door.waiting');
		if (file.status !== 'downloading') return `${file.number} · ${statusLabel(file.status)}`;
		return `${file.number} · ${speed(file.speed)} · ${eta(file.size - file.received, file.speed)}`;
	});
	const num = $derived(String(index).padStart(2, '0'));
</script>

{#if file}
	<button class="door" class:selected type="button" aria-pressed={selected} onclick={onselect}>
		<span class="top">
			<span class="caps">{t('scene.door', { n: '' })}<b class="mono">{num}</b></span>
			{#if file.size > 0}<span class="mono">{pct(p)}</span>{/if}
		</span>
		<span class="name">{file.name || file.number}</span>
		<span
			class="bar"
			role="progressbar"
			aria-valuenow={Math.round(p)}
			aria-valuemin={0}
			aria-valuemax={100}><i style:width="{p}%"></i></span
		>
		<span class="mono line">{line}</span>
	</button>
{:else}
	<div class="door free">
		<span class="top"
			><span class="caps">{t('scene.door', { n: '' })}<b class="mono">{num}</b></span></span
		>
		<span class="name">{t('door.free').toLowerCase()}</span>
		<span class="bar"></span>
		<span class="mono line">{line}</span>
	</div>
{/if}

<style>
	.door {
		min-width: 0;
		text-align: left;
		font: inherit;
		color: inherit;
		display: flex;
		flex-direction: column;
		gap: 6px;
		padding: 12px 14px 14px;
		border-radius: 14px;
		background: var(--surface);
		border: 1px solid var(--line);
		box-shadow: inset 0 1px 0 var(--highlight);
	}
	button.door {
		cursor: pointer;
	}
	button.door:hover {
		background: var(--surface-2);
	}
	.door.selected {
		background: var(--surface-2);
		border-color: var(--line-2);
	}
	.top {
		display: flex;
		justify-content: space-between;
		align-items: baseline;
	}
	.top .caps b {
		font-weight: 500;
		font-size: 11px;
		letter-spacing: 0;
		color: var(--text);
	}
	.selected .top .caps b {
		color: var(--accent-text);
	}
	.top .mono {
		font-size: 12px;
	}
	.name {
		font-size: 13px;
		line-height: 18px;
		font-weight: 600;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.free .name {
		color: var(--text-3);
		font-weight: 500;
	}
	.bar {
		display: block;
		height: 2px;
		border-radius: 2px;
		background: var(--track);
	}
	.bar i {
		display: block;
		height: 2px;
		border-radius: 2px;
		background: var(--accent);
	}
	.line {
		font-size: 11px;
		line-height: 14px;
		color: var(--text-3);
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
</style>
