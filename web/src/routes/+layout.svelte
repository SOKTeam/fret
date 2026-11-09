<script lang="ts">
	import '@fontsource/big-shoulders-stencil-display/800';
	import '@fontsource/big-shoulders-stencil-display/900';
	import '@fontsource/ibm-plex-sans-condensed/400';
	import '@fontsource/ibm-plex-sans-condensed/500';
	import '@fontsource/ibm-plex-sans-condensed/600';
	import '@fontsource/ibm-plex-sans-condensed/700';
	import '@fontsource/ibm-plex-mono/400';
	import '@fontsource/ibm-plex-mono/500';
	import '@fontsource/ibm-plex-mono/700';
	import '@fontsource/libre-barcode-128/latin-400';
	import '../app.css';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
</script>

{@render children()}
