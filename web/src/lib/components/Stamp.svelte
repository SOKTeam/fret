<script lang="ts">
	import { statusLabel, statusStamp, toneOf, type Status } from '#lib/statuses.ts';
	import { t } from '#lib/i18n/index.svelte.ts';

	let {
		status,
		size = 15,
		unpacked = false
	}: { status: Status; size?: number; unpacked?: boolean } = $props();
	const info = $derived(
		status === 'finished' && unpacked
			? { label: t('status.unpacked'), stamp: t('stamp.unpacked'), tone: 'ok' as const }
			: { label: statusLabel(status), stamp: statusStamp(status), tone: toneOf(status) }
	);
</script>

<span class="stamp tone-{info.tone}" style:font-size="{size}px" title={info.label}
	>{info.stamp}</span
>

<style>
	/* On label paper: fixed colours, readable in both themes. */
	.tone-dock {
		color: #5d5c57;
	}
	.tone-transit {
		color: #9a7400;
	}
	.tone-customs {
		color: #2b6fd6;
	}
	.tone-notice {
		color: #c46a00;
	}
	.tone-ok {
		color: #1f8a4e;
	}
	.tone-ko {
		color: #d3341f;
	}
</style>
