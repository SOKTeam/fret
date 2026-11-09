<script lang="ts">
	import { resolve } from '$app/paths';
	import type { FileView } from '#lib/api.ts';
	import { bytes, clock, parcelDir, percent, speed } from '#lib/format.ts';
	import Stamp from './Stamp.svelte';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { carrierTitle } from '#lib/carriers.svelte.ts';

	// Small parcel label, for the dock columns.
	let { file }: { file: FileView } = $props();

	const ko = $derived(
		file.status === 'offline' || file.status === 'corrupted' || file.status === 'duplicate'
	);
	const moving = $derived(file.status === 'downloading' || file.status === 'paused');
	const dir = $derived(parcelDir(file));
	const p = $derived(percent(file.received, file.size));
	const meta = $derived.by(() => {
		if (file.status === 'downloading')
			return `${bytes(file.received)} / ${bytes(file.size)} · ${speed(file.speed)}`;
		if (file.status === 'retrying' && file.waitUntil)
			return t('card.retryAt', { time: clock(file.waitUntil) });
		if (file.status === 'waiting' && file.waitUntil)
			return t('card.customsUntil', { time: clock(file.waitUntil) });
		if (file.status === 'finished' && file.unpackError) return file.unpackError;
		if (file.error) return file.error;
		return [carrierTitle(file.hoster), file.size >= 0 ? bytes(file.size) : '']
			.filter(Boolean)
			.join(' · ');
	});
</script>

<a class="mini" class:ko href={resolve('/(app)/parcels/[id]', { id: file.number })}>
	<span class="n">{t('card.number', { number: file.number })}</span>
	<b
		>{#if dir}<span class="sd">{dir}/</span>{/if}{file.name || file.url}</b
	>
	<span class="m">{meta}</span>
	{#if moving && file.size > 0}
		<span
			class="bar"
			style:--p="{p}%"
			role="progressbar"
			aria-valuenow={Math.round(p)}
			aria-valuemin={0}
			aria-valuemax={100}
		></span>
	{/if}
	<Stamp status={file.status} unpacked={file.unpacked} size={14} />
</a>

<style>
	.mini {
		background: var(--label);
		color: var(--label-ink);
		border: 1px solid var(--label-line);
		border-radius: var(--r-sm);
		padding: 8px 10px 10px;
		display: flex;
		flex-direction: column;
		gap: 4px;
		text-decoration: none;
		min-width: 0;
	}
	.mini:hover {
		outline: 2px solid var(--accent);
		outline-offset: -1px;
	}
	.n {
		font-family: var(--font-mono);
		font-size: 10px;
		font-weight: 700;
		letter-spacing: 0.08em;
	}
	b {
		font-size: 14px;
		line-height: 1.2;
		word-break: break-all;
	}
	.sd {
		font-weight: 400;
		color: var(--text-2);
	}
	.m {
		font-size: 12px;
		color: var(--label-2);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.bar {
		height: 4px;
		background: #dddbd2;
		position: relative;
		display: block;
	}
	.bar::after {
		content: '';
		position: absolute;
		inset: 0;
		width: var(--p);
		background: #111213;
	}
	.mini :global(.stamp) {
		align-self: flex-start;
		margin-top: 3px;
	}
	.ko b {
		text-decoration: line-through;
		opacity: 0.6;
	}
</style>
