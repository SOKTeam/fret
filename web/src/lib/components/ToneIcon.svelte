<script lang="ts">
	// The icon that goes with a state word: a check when it works, a warning when it does not.
	// A neutral state has no icon: its word is enough.
	let { tone, size = 14 }: { tone: 'ok' | 'ko' | 'dock' | 'customs' | 'notice'; size?: number } =
		$props();
</script>

{#if tone === 'ok' || tone === 'customs'}
	<svg
		width={size}
		height={size}
		viewBox="0 0 24 24"
		fill="none"
		stroke="currentColor"
		stroke-width="2"
		stroke-linecap="round"
		stroke-linejoin="round"
		aria-hidden="true"><path d="M20 6 9 17l-5-5" /></svg
	>
{:else if tone === 'ko' || tone === 'notice'}
	<svg
		width={size}
		height={size}
		viewBox="0 0 24 24"
		fill="none"
		stroke="currentColor"
		stroke-width="1.8"
		stroke-linecap="round"
		stroke-linejoin="round"
		aria-hidden="true"
		><path d="M12 9v4M12 17h.01" /><path
			d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"
		/></svg
	>
{/if}
