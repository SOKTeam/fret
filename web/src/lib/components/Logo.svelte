<script lang="ts">
	// Fret logo (docs/brand/logo/fret-icon.svg): the SOKTeam cube, sealed with a yellow tape.
	// Same drawing as the S.O.K cube; the ink follows the theme, the tape is the accent.
	let { size = 28 }: { size?: number } = $props();
</script>

<svg
	viewBox="0 0 512 508"
	width={size}
	height={size}
	fill="none"
	stroke-width="40"
	stroke-linejoin="round"
	stroke-linecap="round"
	aria-hidden="true"
>
	<path d="M124 121 256 62 442 146 256 229 70 146 70 360 256 446 442 360 442 146" class="ink" />
	<path d="M256 284V446" class="ink" />
	<path d="M168 106 349 188V356" class="tape" />
</svg>

<style>
	.ink {
		stroke: var(--text);
	}
	.tape {
		stroke: var(--logo-tape);
	}
</style>
