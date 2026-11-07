<script lang="ts">
	// Icône Fret (docs/brand/logo/fret-icon.svg) : plaque jaune, F pochoir, code-barres.
	let { size = 30 }: { size?: number } = $props();
</script>

<svg viewBox="0 0 64 64" width={size} height={size} aria-hidden="true">
	<rect width="64" height="64" rx="6" fill="#FFC400" />
	<g fill="#111213">
		<rect x="13" y="11" width="8" height="19" />
		<rect x="13" y="33" width="8" height="20" />
		<rect x="24" y="11" width="27" height="8" />
		<rect x="24" y="25" width="18" height="7" />
		<rect x="27" y="40" width="3" height="13" />
		<rect x="31.5" y="40" width="1.5" height="13" />
		<rect x="34.5" y="40" width="1.5" height="13" />
		<rect x="37.5" y="40" width="3" height="13" />
		<rect x="42" y="40" width="1.5" height="13" />
		<rect x="45" y="40" width="2.5" height="13" />
		<rect x="49" y="40" width="1.5" height="13" />
	</g>
</svg>
