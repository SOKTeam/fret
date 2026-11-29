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
	import { scene } from '#lib/scene.svelte.ts';
	import Logo from '#lib/components/Logo.svelte';
	import { t } from '#lib/i18n/index.svelte.ts';
	import type { LayoutProps } from './$types';

	let { data, children }: LayoutProps = $props();

	const dockHref = resolve('/(app)');
	const settingsHref = resolve('/(app)/settings');
	const nav = $derived([
		{ href: dockHref, label: t('nav.dock'), count: queue.loaded ? queue.files.length : null },
		{ href: resolve('/(app)/warehouse'), label: t('nav.warehouse'), count: null },
		{ href: resolve('/(app)/carriers'), label: t('nav.carriers'), count: null }
	]);

	// A parcel page belongs to the dock.
	const current = $derived(
		page.route.id?.startsWith('/(app)/parcels') ? dockHref : page.url.pathname
	);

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

	// N opens a new shipment from anywhere, outside text fields.
	function onKey(e: KeyboardEvent) {
		if (e.key !== 'n' && e.key !== 'N') return;
		if (e.metaKey || e.ctrlKey || e.altKey || e.defaultPrevented) return;
		const el = e.target as HTMLElement | null;
		if (el && (el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName))) return;
		e.preventDefault();
		void goto(resolve('/(app)/shipments/new'));
	}

	async function logout() {
		await api.post('/auth/logout').catch(() => {});
		live.disconnect();
		setAuthState(null);
		await goto(resolve('/(gate)/login'), { replaceState: true });
	}
</script>

<svelte:window onkeydown={onKey} />

<div class="shell" class:with-scene={!!scene.content}>
	<div class="work">
		<header class="top">
			<a class="brand" href={dockHref}><Logo />Fret</a>
			<nav aria-label={t('nav.label')}>
				{#each nav as item (item.href)}
					<a href={item.href} aria-current={current === item.href ? 'page' : undefined}>
						{item.label}{#if item.count !== null}<sup class="mono">{item.count}</sup>{/if}
					</a>
				{/each}
			</nav>
			<div class="right">
				<span class="link mono" data-state={live.state} title={linkLabel}>
					<i aria-hidden="true"></i><span>{linkLabel}</span>
					{#if queue.state && queue.state.speed > 0}<b>{speed(queue.state.speed)}</b>{/if}
				</span>
				{#if data.auth.mode === 'password'}
					<button class="btn btn-ghost btn-sm" type="button" onclick={logout}
						>{t('nav.logout')}</button
					>
				{/if}
				<a
					class="icon"
					href={settingsHref}
					aria-label={t('nav.settings')}
					title={t('nav.settings')}
					aria-current={current === settingsHref ? 'page' : undefined}
				>
					<svg
						width="18"
						height="18"
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="1.5"
						stroke-linecap="round"
						aria-hidden="true"
						><path d="M4 7h10M18 7h2M4 17h4M12 17h8" /><circle cx="16" cy="7" r="2" /><circle
							cx="10"
							cy="17"
							r="2"
						/></svg
					>
				</a>
			</div>
		</header>
		<main>
			{@render children()}
		</main>
	</div>
	{#if scene.content}
		<aside class="scene" aria-label={t('scene.label')}>
			{@render scene.content()}
		</aside>
	{/if}
</div>

<style>
	.shell {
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
		display: flex;
		align-items: center;
		gap: 12px 40px;
		padding: 28px 54px 0;
		flex-wrap: wrap;
	}
	.brand {
		display: flex;
		align-items: center;
		gap: 10px;
		font-size: 17px;
		font-weight: 650;
		letter-spacing: -0.03em;
		text-decoration: none;
	}
	nav {
		display: flex;
		gap: 4px 28px;
		flex-wrap: wrap;
	}
	nav a {
		display: flex;
		align-items: flex-start;
		gap: 4px;
		font-size: 26px;
		line-height: 30px;
		font-weight: 600;
		letter-spacing: -0.035em;
		color: var(--text-3);
		text-decoration: none;
	}
	nav a:hover {
		color: var(--text-2);
	}
	nav a[aria-current='page'] {
		color: var(--text);
	}
	nav sup {
		font-size: 11px;
		line-height: 14px;
		font-weight: 500;
		letter-spacing: 0;
		margin-top: 2px;
	}
	nav a[aria-current='page'] sup {
		color: var(--accent-text);
	}
	.right {
		margin-left: auto;
		display: flex;
		gap: 14px;
		align-items: center;
	}
	.link {
		display: inline-flex;
		align-items: center;
		gap: 8px;
		font-size: 12px;
		color: var(--text-3);
	}
	.link b {
		font-weight: 400;
		color: var(--text);
	}
	.link i {
		width: 6px;
		height: 6px;
		border-radius: 50%;
		background: var(--text-3);
	}
	.link[data-state='open'] i {
		background: var(--ok);
	}
	.link[data-state='lost'] i {
		background: var(--err);
	}
	.icon {
		width: 32px;
		height: 32px;
		border-radius: var(--r);
		display: flex;
		align-items: center;
		justify-content: center;
		color: var(--text-2);
	}
	.icon:hover,
	.icon[aria-current='page'] {
		background: var(--surface-2);
		color: var(--text);
	}
	main {
		flex: 1;
		width: 100%;
		max-width: 1280px;
		padding: 56px 54px 32px;
		display: flex;
		flex-direction: column;
		gap: 24px;
	}
	.with-scene main {
		max-width: none;
	}
	.scene {
		flex: 1 1 440px;
		min-width: 0;
		border-left: 1px solid var(--line);
		background:
			radial-gradient(60% 38% at 50% 30%, var(--lamp), transparent 72%),
			radial-gradient(120% 55% at 50% 0%, var(--ambient), transparent 70%), var(--scene);
		padding: 48px 44px 36px;
		display: flex;
		flex-direction: column;
		align-items: center;
	}
	@media (max-width: 1100px) {
		.scene {
			border-left: 0;
			border-top: 1px solid var(--line);
		}
	}
	@media (max-width: 640px) {
		.top {
			padding: 20px 16px 0;
			gap: 12px 20px;
		}
		nav a {
			font-size: 22px;
		}
		.right {
			margin-left: 0;
			width: 100%;
		}
		.link span {
			display: none;
		}
		main {
			padding: 32px 16px 28px;
		}
		.scene {
			padding: 32px 16px;
		}
	}
</style>
