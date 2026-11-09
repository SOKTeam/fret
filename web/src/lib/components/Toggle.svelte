<script lang="ts">
	// Switch of the identity (docs/brand/identity.html): yellow plate when on, grey when off.
	let {
		checked,
		label,
		disabled = false,
		onchange
	}: {
		checked: boolean;
		label: string; // accessible name
		disabled?: boolean;
		onchange: (value: boolean) => void;
	} = $props();
</script>

<button
	class="toggle"
	class:off={!checked}
	type="button"
	role="switch"
	aria-checked={checked}
	aria-label={label}
	{disabled}
	onclick={() => onchange(!checked)}
>
	<i aria-hidden="true"></i>
</button>

<style>
	.toggle {
		border: 0;
		padding: 0;
		background: none;
		cursor: pointer;
		flex: none;
	}
	.toggle:disabled {
		cursor: not-allowed;
		opacity: 0.45;
	}
	i {
		width: 40px;
		height: 22px;
		border-radius: 2px;
		background: var(--accent);
		position: relative;
		display: block;
	}
	i::after {
		content: '';
		position: absolute;
		right: 3px;
		top: 3px;
		width: 16px;
		height: 16px;
		background: var(--accent-ink);
		border-radius: 1px;
		transition:
			left 0.15s,
			right 0.15s;
	}
	.off i {
		background: var(--surface-3);
	}
	.off i::after {
		right: auto;
		left: 3px;
		background: var(--text-3);
	}
	.toggle:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 3px;
	}
</style>
