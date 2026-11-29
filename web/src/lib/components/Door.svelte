<script lang="ts">
	import { resolve } from '$app/paths';
	import type { FileView } from '#lib/api.ts';
	import { bytes, eta, pct, percent, speed } from '#lib/format.ts';
	import { statusLabel } from '#lib/statuses.ts';
	import { t } from '#lib/i18n/index.svelte.ts';

	// Dock door: empty (shutter down), or occupied by a file being loaded.
	let { index, file }: { index: number; file?: FileView } = $props();

	const p = $derived(file ? percent(file.received, file.size) : 0);
	// The shutter rises as loading progresses.
	const shutter = $derived(file ? Math.max(8, 70 - p * 0.62) : 100);
	const line = $derived.by(() => {
		if (!file) return '';
		if (file.status !== 'downloading') return statusLabel(file.status);
		return t('door.left', {
			speed: speed(file.speed),
			eta: eta(file.size - file.received, file.speed)
		});
	});
</script>

<div class="door" class:busy={!!file}>
	<div class="num"><span>{t('door.label')}</span><b>{String(index).padStart(2, '0')}</b></div>
	<div class="bay">
		<div class="shutter" style:height="{shutter}%"></div>
		{#if file}
			<a class="cargo" href={resolve('/(app)/parcels/[id]', { id: file.number })}>
				<b>{file.name || file.number}</b>
				<span>{line}</span>
				<i style:--p="{p}%"></i>
			</a>
		{:else}
			<span class="free">{t('door.free')}</span>
		{/if}
	</div>
	<div class="ft mono">
		{file
			? `${file.number} · ${statusLabel(file.status).toLowerCase()} ${pct(p)}${file.size > 0 ? ` · ${bytes(file.size)}` : ''}`
			: t('door.waiting')}
	</div>
</div>

<style>
	.door {
		background: var(--surface-2);
		border: 1px solid var(--line);
		display: flex;
		flex-direction: column;
		min-width: 0;
	}
	.num {
		display: flex;
		justify-content: space-between;
		align-items: center;
		padding: 5px 10px;
		background: var(--surface-3);
		color: var(--text-2);
		font-weight: 700;
		font-size: 12px;
		font-family: var(--font-mono);
		letter-spacing: 0.06em;
	}
	.busy .num {
		background: var(--accent);
		color: var(--accent-ink);
	}
	.num b {
		font-family: var(--font-display);
		font-size: 22px;
		line-height: 1;
	}
	.bay {
		height: 92px;
		position: relative;
		overflow: hidden;
		background: #0b0b0c;
	}
	.shutter {
		position: absolute;
		left: 0;
		right: 0;
		top: 0;
		background: repeating-linear-gradient(180deg, #3a3b3f 0 7px, #2b2c2f 7px 9px);
		border-bottom: 4px solid #4a4b50;
		transition: height 0.6s;
	}
	.cargo {
		position: absolute;
		left: 10px;
		right: 10px;
		bottom: 8px;
		font-size: 12px;
		color: #efeee8;
		display: flex;
		flex-direction: column;
		gap: 3px;
		text-decoration: none;
	}
	.cargo b {
		font-size: 13px;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.cargo span {
		color: #a3a199;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.cargo i {
		display: block;
		height: 5px;
		background: #2b2c2f;
		position: relative;
	}
	.cargo i::after {
		content: '';
		position: absolute;
		inset: 0;
		width: var(--p);
		background: #ffc400;
		transition: width 0.25s linear;
	}
	.free {
		position: absolute;
		inset: 0;
		display: grid;
		place-items: center;
		font-family: var(--font-display);
		font-weight: 800;
		font-size: 22px;
		color: #77787c;
		letter-spacing: 0.06em;
	}
	.ft {
		padding: 6px 10px;
		font-size: 11px;
		color: var(--text-2);
	}
</style>
