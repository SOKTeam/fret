<script lang="ts">
	import { statuses, type Status } from '#lib/statuses.ts';

	let {
		status,
		size = 15,
		unpacked = false
	}: { status: Status; size?: number; unpacked?: boolean } = $props();
	const info = $derived(
		status === 'finished' && unpacked
			? { label: 'Livré et déballé', stamp: 'Déballé', tone: 'ok' as const }
			: statuses[status]
	);
</script>

<span class="stamp tone-{info.tone}" style:font-size="{size}px" title={info.label}
	>{info.stamp}</span
>

<style>
	/* Sur papier d'étiquette : couleurs fixes, lisibles dans les deux thèmes. */
	.tone-quai {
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
