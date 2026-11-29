<script lang="ts">
	import type { Snippet } from 'svelte';

	// Screen title: a sentence in large type, then one line that explains it.
	// `lead` replaces `subtitle` when the line needs markup (figures in mono).
	let {
		title,
		subtitle,
		lead,
		aside
	}: { title: string; subtitle?: string; lead?: Snippet; aside?: Snippet } = $props();
</script>

<div class="ttl">
	<div>
		<h1 class="display">{title}</h1>
		{#if lead}<p>{@render lead()}</p>{:else if subtitle}<p>{subtitle}</p>{/if}
	</div>
	{#if aside}<div class="aside">{@render aside()}</div>{/if}
</div>

<style>
	.ttl {
		display: flex;
		justify-content: space-between;
		align-items: flex-end;
		gap: 12px;
		flex-wrap: wrap;
	}
	h1 {
		margin: 0;
		font-size: clamp(36px, 5vw, var(--fs-display));
		line-height: 1.04;
		letter-spacing: -0.04em;
	}
	p {
		margin: 10px 0 0;
		color: var(--text-2);
		font-size: 17px;
		line-height: 24px;
		letter-spacing: -0.01em;
	}
	p :global(.fig) {
		font-family: var(--font-mono);
		color: var(--text);
	}
	.aside {
		color: var(--text-2);
	}
</style>
