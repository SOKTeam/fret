<script lang="ts">
	import type { Snippet } from 'svelte';

	let { title, subtitle, aside }: { title: string; subtitle?: string; aside?: Snippet } = $props();
</script>

<div class="ttl">
	<div>
		<h1 class="stencil">{title}</h1>
		{#if subtitle}<p>{subtitle}</p>{/if}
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
		font-size: clamp(46px, 6vw, var(--fs-display));
		line-height: 0.85;
	}
	p {
		margin: 6px 0 0;
		color: var(--text-2);
		font-size: 14px;
	}
	.aside {
		color: var(--text-2);
	}
</style>
