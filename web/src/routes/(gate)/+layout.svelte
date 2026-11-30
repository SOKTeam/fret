<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Health } from '#lib/api.ts';
	import Logo from '#lib/components/Logo.svelte';
	import { t } from '#lib/i18n/index.svelte.ts';
	import type { LayoutProps } from './$types';

	// Sign-in and first run, as in S.O.K: the form at the left, the Fret cube lit at the right.
	// Nothing of the dock before the access.
	let { children }: LayoutProps = $props();

	let version = $state('');
	onMount(async () => {
		version = (await api.get<Health>('/health').catch(() => null))?.version ?? '';
	});
</script>

<div class="gate">
	<div class="work">
		<header class="top">
			<span class="brand"><Logo />Fret</span>
		</header>
		<main>
			<div class="form">
				{@render children()}
			</div>
		</main>
	</div>
	<aside class="scene" aria-hidden="true">
		<div class="cube"><Logo size={170} /></div>
		<div class="floor"></div>
		<p class="caps">Fret</p>
		{#if version}<p class="mono version">{t('gate.version', { version })}</p>{/if}
		<p class="foot">{t('gate.footer')}</p>
	</aside>
</div>

<style>
	.gate {
		min-height: 100dvh;
		display: flex;
		flex-wrap: wrap;
	}
	.work {
		flex: 999 1 640px;
		min-width: 0;
		display: flex;
		flex-direction: column;
	}
	.top {
		padding: 28px 54px 0;
	}
	.brand {
		display: flex;
		align-items: center;
		gap: 10px;
		font-size: 17px;
		font-weight: 650;
		letter-spacing: -0.03em;
	}
	main {
		flex: 1;
		display: flex;
		align-items: center;
		padding: 32px 54px 64px;
	}
	.form {
		width: 100%;
		max-width: 470px;
		margin-left: clamp(0px, 8vw, 120px);
	}
	/* What the pages put in the form column. */
	.form :global(form) {
		margin-top: 30px;
		display: grid;
		gap: 16px;
	}
	.form :global(.field > label) {
		font-size: 13px;
		font-weight: 600;
		letter-spacing: 0;
		text-transform: none;
		color: var(--text-2);
	}
	.form :global(.input) {
		height: 44px;
	}
	.form :global(.btn-primary) {
		margin-top: 8px;
		width: 100%;
		height: 46px;
	}
	.scene {
		flex: 1 1 440px;
		min-width: 0;
		border-left: 1px solid var(--line);
		background:
			radial-gradient(60% 38% at 50% 40%, var(--lamp), transparent 72%),
			radial-gradient(120% 55% at 50% 0%, var(--ambient), transparent 70%), var(--scene);
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		padding: 48px 44px;
	}
	.cube {
		filter: drop-shadow(0 30px 40px var(--label-shadow));
	}
	.floor {
		margin-top: 26px;
		width: 230px;
		height: 22px;
		border-radius: 50%;
		background: radial-gradient(closest-side, var(--floor), transparent);
	}
	.scene .caps {
		margin: 34px 0 0;
	}
	.version {
		margin: 6px 0 0;
		font-size: 12.5px;
		color: var(--text-3);
	}
	.foot {
		margin: 18px 0 0;
		font-size: 13px;
		color: var(--text-3);
	}
	@media (max-width: 1100px) {
		.scene {
			display: none;
		}
	}
	@media (max-width: 640px) {
		.top {
			padding: 20px 16px 0;
		}
		main {
			padding: 32px 16px 40px;
		}
		.form {
			margin-left: 0;
		}
	}
</style>
