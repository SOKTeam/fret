<script lang="ts" generics="T extends string | number">
	// Words to choose one of, the chosen one in ink, as in S.O.K: "Sombre  Clair  Système".
	// A radio group.
	let {
		label,
		options,
		value,
		mono = false,
		onchoose
	}: {
		label: string;
		options: { value: T; label: string }[];
		value: T;
		/** Figures (1 2 3…) in mono. */
		mono?: boolean;
		onchoose: (value: T) => void;
	} = $props();
</script>

<span class="choice" class:mono role="radiogroup" aria-label={label}>
	{#each options as option (option.value)}
		<button
			type="button"
			role="radio"
			aria-checked={option.value === value}
			onclick={() => option.value !== value && onchoose(option.value)}>{option.label}</button
		>
	{/each}
</span>

<style>
	.choice {
		display: flex;
		flex-wrap: wrap;
		justify-content: flex-end;
		gap: 4px 14px;
		font-size: 13.5px;
	}
	.choice.mono {
		gap: 4px 12px;
		font-family: var(--font-mono);
		font-size: 13px;
	}
	button {
		border: 0;
		background: none;
		padding: 0;
		font: inherit;
		color: var(--text-3);
		cursor: pointer;
	}
	button:hover {
		color: var(--text-2);
	}
	button[aria-checked='true'] {
		color: var(--text);
		font-weight: 500;
	}
</style>
