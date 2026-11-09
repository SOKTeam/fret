<script lang="ts">
	import Logo from '#lib/components/Logo.svelte';
	import { t } from '#lib/i18n/index.svelte.ts';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
</script>

<div class="gate">
	<div class="hazard"></div>
	<main>
		<div class="brand">
			<Logo size={44} />
			<span class="stencil">Fret</span>
		</div>
		<div class="card">
			{@render children()}
		</div>
		<p class="foot mono">{t('gate.footer')}</p>
	</main>
</div>

<style>
	.gate {
		min-height: 100dvh;
		display: flex;
		flex-direction: column;
	}
	main {
		flex: 1;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 24px;
		padding: 32px 16px 48px;
	}
	.brand {
		display: flex;
		align-items: center;
		gap: 12px;
		font-size: 44px;
		line-height: 1;
	}
	.card {
		width: 100%;
		max-width: 420px;
		background: var(--label);
		color: var(--label-ink);
		border: 1px solid var(--label-line);
		border-radius: var(--r);
		box-shadow: var(--shadow);
		position: relative;
		overflow: hidden;
	}
	/* Content of the access label, shared by sign-in and first run. */
	.card :global(form) {
		display: flex;
		flex-direction: column;
		gap: 16px;
		padding: 18px 22px 22px;
	}
	.card :global(.head) {
		display: flex;
		justify-content: space-between;
		gap: 12px;
		font-family: var(--font-mono);
		font-size: 11px;
		font-weight: 700;
		letter-spacing: 0.08em;
		text-transform: uppercase;
		padding-bottom: 10px;
		border-bottom: 2px solid var(--label-ink);
	}
	.card :global(h1) {
		margin: 0;
		font-size: 46px;
		line-height: 0.9;
	}
	.card :global(.lead) {
		margin: -6px 0 0;
		color: var(--label-2);
		font-size: 14px;
	}
	.card :global(.field > label),
	.card :global(.hint) {
		color: var(--label-2);
	}
	.card :global(.input) {
		background: #fff;
		color: var(--label-ink);
		border-color: var(--label-line);
	}
	.card :global(.alert) {
		background: rgb(211 52 31 / 0.08);
		border-left-color: #d3341f;
		color: var(--label-ink);
	}
	.card :global(.btn-primary) {
		width: 100%;
	}
	.card :global(.stamp) {
		position: absolute;
		right: 18px;
		top: 52px;
		font-size: 18px;
		color: #5d5c57;
		transform: rotate(-8deg);
		background: rgb(244 243 236 / 0.9);
	}
	.foot {
		color: var(--text-3);
		margin: 0;
	}
</style>
