<script lang="ts">
	import type { Snippet } from 'svelte';

	// A line of the settings, as in S.O.K: its name, a dotted line, its value at the right
	// (or what sets it: words to choose, a field…).
	let {
		label,
		value = '',
		tone = 'mono',
		id,
		children
	}: {
		label: string;
		value?: string;
		/** mono: a path or a figure; ui: a word; muted: a state. */
		tone?: 'mono' | 'ui' | 'muted';
		id?: string;
		children?: Snippet;
	} = $props();
</script>

<div class="line">
	<span class="name" {id}>{label}</span>
	<span class="dots" aria-hidden="true"></span>
	{#if children}
		{@render children()}
	{:else}
		<span class="value {tone}" title={value}>{value}</span>
	{/if}
</div>

<style>
	.line {
		display: flex;
		align-items: center;
		gap: 10px;
		min-height: 34px;
		font-size: 14px;
		color: var(--text-2);
	}
	.name {
		flex: none;
	}
	.dots {
		flex: 1;
		min-width: 20px;
		transform: translateY(3px);
		border-bottom: 1px dotted var(--line-2);
	}
	.value {
		min-width: 0;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
		color: var(--text);
	}
	.value.mono {
		font-family: var(--font-mono);
		font-size: 13px;
	}
	.value.ui {
		font-size: 13.5px;
	}
	.value.muted {
		font-size: 13.5px;
		color: var(--text-2);
	}
</style>
