<script lang="ts">
	import { code128 } from '#lib/barcode.ts';

	// Label barcode, generated from the parcel number (FR-0042 → FR0042).
	let { value, size = 42 }: { value: string; size?: number } = $props();
	const data = $derived(value.replace(/[^A-Z0-9]/gi, '').toUpperCase());
</script>

<span class="bc" style:font-size="{size}px" role="img" aria-label={value}>{code128(data)}</span>

<style>
	.bc {
		display: block;
		font-family: var(--font-barcode);
		font-weight: 400;
		line-height: 1;
		white-space: nowrap;
		overflow: hidden;
		color: var(--label-ink);
	}
</style>
