<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api } from '#lib/api.ts';
	import { loadCarrierTitles } from '#lib/carriers.svelte.ts';
	import { setAuthState } from '#lib/auth.ts';
	import { speed } from '#lib/format.ts';
	import { live } from '#lib/live.svelte.ts';
	import { queue } from '#lib/queue.svelte.ts';
	import Logo from '#lib/components/Logo.svelte';
	import { t } from '#lib/i18n/index.svelte.ts';
	import type { LayoutProps } from './$types';

	let { data, children }: LayoutProps = $props();

	const nav = $derived([
		{ href: resolve('/(app)'), label: t('nav.dock') },
		{ href: resolve('/(app)/warehouse'), label: t('nav.warehouse') },
		{ href: resolve('/(app)/carriers'), label: t('nav.carriers') },
		{ href: resolve('/(app)/settings'), label: t('nav.settings') }
	]);

	const linkLabel = $derived(t(`link.${live.state}`));

	onMount(() => {
		void loadCarrierTitles();
		queue.start();
		live.connect();
		return () => {
			queue.stop();
			live.disconnect();
		};
	});

	async function logout() {
		await api.post('/auth/logout').catch(() => {});
		live.disconnect();
		setAuthState(null);
		await goto(resolve('/(gate)/login'), { replaceState: true });
	}
</script>

<div class="shell">
	<header class="top">
		<a class="brand stencil" href={resolve('/(app)')}><Logo />Fret</a>
		<nav aria-label={t('nav.label')}>
			{#each nav as item (item.href)}
				<a href={item.href} aria-current={page.url.pathname === item.href ? 'page' : undefined}>
					{item.label}
				</a>
			{/each}
		</nav>
		<div class="right">
			<span class="link mono" data-state={live.state} title={linkLabel}>
				<i aria-hidden="true"></i><span>{linkLabel}</span>
			</span>
			{#if queue.state && queue.state.speed > 0}
				<span class="rate mono">{speed(queue.state.speed)}</span>
			{/if}
			<a class="btn btn-primary" href={resolve('/(app)/shipments/new')}>+ {t('shipment.new')}</a>
			{#if data.auth.mode === 'password'}
				<button class="btn btn-ghost" type="button" onclick={logout}>{t('nav.logout')}</button>
			{/if}
		</div>
	</header>
	<main>
		{@render children()}
	</main>
</div>

<style>
	.shell {
		min-height: 100dvh;
		display: flex;
		flex-direction: column;
	}
	.top {
		display: flex;
		align-items: center;
		gap: 12px 20px;
		padding: 10px 20px;
		border-bottom: 1px solid var(--line);
		background: var(--surface);
		flex-wrap: wrap;
		position: sticky;
		top: 0;
		z-index: 10;
	}
	.brand {
		display: flex;
		align-items: center;
		gap: 8px;
		font-size: 26px;
		text-decoration: none;
	}
	nav {
		display: flex;
		gap: 4px;
		font-size: 14px;
		flex-wrap: wrap;
	}
	nav a {
		padding: 6px 12px;
		color: var(--text-2);
		border-radius: var(--r);
		text-decoration: none;
	}
	nav a:hover {
		color: var(--text);
	}
	nav a[aria-current='page'] {
		background: var(--text);
		color: var(--bg);
		font-weight: 600;
	}
	.right {
		margin-left: auto;
		display: flex;
		gap: 10px;
		align-items: center;
	}
	.link {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		color: var(--text-2);
	}
	.rate {
		color: var(--text-2);
	}
	.link i {
		width: 8px;
		height: 8px;
		border-radius: 50%;
		background: var(--text-3);
	}
	.link[data-state='open'] i {
		background: var(--ok);
	}
	.link[data-state='lost'] i {
		background: var(--err);
	}
	main {
		flex: 1;
		width: 100%;
		max-width: 1280px;
		margin: 0 auto;
		padding: 24px 22px 40px;
		display: flex;
		flex-direction: column;
		gap: 20px;
	}
	@media (max-width: 640px) {
		.top {
			padding: 10px 16px;
		}
		.right {
			margin-left: 0;
			width: 100%;
		}
		.link span,
		.rate {
			display: none;
		}
		.right .btn-primary {
			margin-left: auto;
		}
		main {
			padding: 20px 16px 32px;
		}
	}
</style>
