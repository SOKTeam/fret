<script lang="ts">
	import type { Tone } from '#lib/statuses.ts';
	import { inkOf } from '#lib/ink.ts';

	// The large stamp of a step, inked on label paper: a double frame, a small line on top,
	// the step in capitals, a small line below. Needs the "fret-ink" filter of the page
	// (drawn by ShippingLabel or CarrierPanel).
	let { label, top, sub, tone }: { label: string; top: string; sub: string; tone: Tone } = $props();
	const ink = $derived(inkOf(tone));

	// The step fills the 144 units between the two small lines. A monospace capital takes about
	// 0.6 of the type size plus the letter spacing (0.13 of it): 17 fits 11 letters; a longer
	// step ("Return to sender", "Zurück an Absender") gets smaller type, centred on the same line.
	const size = $derived(Math.min(17, 144 / (0.73 * Math.max(1, label.length))));
</script>

<svg viewBox="0 0 176 62" width="176" height="62" role="img" aria-label="{label} {sub}">
	<g filter="url(#fret-ink)">
		<rect
			x="1.75"
			y="1.75"
			width="172.5"
			height="58.5"
			rx="6"
			fill="none"
			stroke={ink}
			stroke-width="3"
		/>
		<rect
			x="6.5"
			y="6.5"
			width="163"
			height="49"
			rx="3"
			fill="none"
			stroke={ink}
			stroke-width="1"
		/>
		<line x1="16" y1="19" x2="160" y2="19" stroke={ink} stroke-width="0.8" />
		<line x1="16" y1="43" x2="160" y2="43" stroke={ink} stroke-width="0.8" />
		<g fill={ink} text-anchor="middle" class="ink-text">
			<text x="88" y="16" font-size="6.5" font-weight="600" letter-spacing="2"
				>{top.toUpperCase()}</text
			>
			<text
				x="88"
				y={31 + size * 0.35}
				font-size={size}
				font-weight="700"
				letter-spacing={size * 0.13}>{label.toUpperCase()}</text
			>
			<text x="88" y="52" font-size="6.5" font-weight="600" letter-spacing="2"
				>{sub.toUpperCase()}</text
			>
		</g>
	</g>
</svg>

<style>
	.ink-text {
		font-family: var(--font-mono);
		font-weight: 600;
	}
</style>
