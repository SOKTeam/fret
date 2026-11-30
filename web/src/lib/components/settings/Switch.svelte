<script lang="ts">
	// A switch of the settings, its name at the left, as in S.O.K: yellow when it is on,
	// dimmed when it cannot change.
	let {
		label,
		checked,
		disabled = false,
		onchange
	}: {
		label: string;
		checked: boolean;
		disabled?: boolean;
		onchange: (checked: boolean) => void;
	} = $props();
</script>

<button
	class="switch"
	type="button"
	role="switch"
	aria-checked={checked}
	{disabled}
	onclick={() => onchange(!checked)}
>
	{label}
	<span class="track" class:on={checked} aria-hidden="true"><span class="knob"></span></span>
</button>

<style>
	.switch {
		width: 100%;
		min-height: 34px;
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 16px;
		border: 0;
		background: none;
		padding: 0;
		text-align: left;
		font: 500 14px var(--font-body);
		color: var(--text);
		cursor: pointer;
	}
	.switch:disabled {
		cursor: default;
		opacity: 0.45;
	}
	.track {
		position: relative;
		flex: none;
		width: 32px;
		height: 19px;
		border-radius: 999px;
		background: var(--line-2);
		transition: background-color 0.15s;
	}
	.track.on {
		background: var(--accent);
	}
	.knob {
		position: absolute;
		top: 3px;
		left: 3px;
		width: 13px;
		height: 13px;
		border-radius: 999px;
		background: var(--text-3);
		transition:
			left 0.15s,
			background-color 0.15s;
	}
	.on .knob {
		left: 16px;
		background: var(--accent-ink);
	}
</style>
