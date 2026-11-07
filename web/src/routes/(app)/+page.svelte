<script lang="ts">
	import { resolve } from '$app/paths';
	import { api, ApiError, type QueueSettings } from '#lib/api.ts';
	import { arrival, bytes, speed } from '#lib/format.ts';
	import { queue } from '#lib/queue.svelte.ts';
	import { isActive, stageOf, stages, type Stage } from '#lib/statuses.ts';
	import Door from '#lib/components/Door.svelte';
	import ParcelCard from '#lib/components/ParcelCard.svelte';
	import ScreenTitle from '#lib/components/ScreenTitle.svelte';
	import type { FileView } from '#lib/api.ts';

	const MAX_PER_STAGE = 30;

	const settings = $derived(queue.state?.settings);
	const active = $derived(
		queue.files.filter((f) => isActive(f.status)).sort((a, b) => a.id - b.id)
	);
	const doors = $derived(
		Array.from({ length: Math.max(settings?.slots ?? 0, active.length) }, (_, i) => active[i])
	);

	const byStage = $derived.by(() => {
		const out: Record<Stage, FileView[]> = {
			dock: [],
			transit: [],
			delivered: [],
			unpacked: [],
			returns: []
		};
		for (const f of queue.files) out[stageOf(f)].push(f);
		// Derniers livrés, déballés et retours en premier.
		for (const s of ['delivered', 'unpacked', 'returns'] as const)
			out[s].sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
		return out;
	});

	const remaining = $derived(
		active.reduce((n, f) => n + (f.size > 0 ? Math.max(0, f.size - f.received) : 0), 0)
	);
	const subtitle = $derived.by(() => {
		const n = queue.files.length;
		if (!n) return 'Aucun colis à quai';
		const parts = [`${n} colis`, `${byStage.transit.length} en transit`];
		if (settings)
			parts.push(
				`${Math.max(0, settings.slots - active.length)} portes libres sur ${settings.slots}`
			);
		const eta = arrival(remaining, queue.state?.speed ?? 0);
		if (eta !== '-') parts.push(`dernière arrivée vers ${eta}`);
		return parts.join(' · ');
	});

	// Envois reçus par la collecte, en attente de confirmation.
	const held = $derived(queue.packages.filter((p) => p.held));
	let confirming = $state(0);
	async function confirmPackage(id: number) {
		confirming = id;
		error = '';
		try {
			await api.post(`/packages/${id}/confirm`);
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Confirmation impossible.';
		} finally {
			confirming = 0;
		}
	}
	async function refusePackage(id: number, name: string) {
		if (!confirm(`Refuser l'envoi collecté « ${name} » ? Ses colis seront retirés du quai.`))
			return;
		try {
			await api.delete(`/packages/${id}`);
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Refus impossible.';
		}
	}

	let toggling = $state(false);
	let error = $state('');
	async function toggleOpen() {
		if (!settings) return;
		toggling = true;
		error = '';
		try {
			await api.put<QueueSettings>('/settings/queue', { ...settings, open: !settings.open });
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Réglage impossible.';
		} finally {
			toggling = false;
		}
	}
</script>

<svelte:head><title>Le quai · Fret</title></svelte:head>

<ScreenTitle title="Le quai" {subtitle} />

{#if queue.error}<p class="alert" role="alert">{queue.error}</p>{/if}
{#if error}<p class="alert" role="alert">{error}</p>{/if}

{#if settings}
	<div class="band" class:closed={!settings.open}>
		<b>{settings.open ? 'QUAI OUVERT' : 'QUAI FERMÉ'}</b>
		<span>{speed(queue.state?.speed ?? 0)}</span>
		<span>Gabarit {settings.speedLimit > 0 ? `${bytes(settings.speedLimit)}/s` : 'illimité'}</span>
		<span>{settings.segments} segments par colis</span>
		<button class="toggle" type="button" onclick={toggleOpen} disabled={toggling}>
			{settings.open ? 'Fermer le quai' : 'Ouvrir le quai'}
		</button>
	</div>
{/if}

{#if held.length}
	<section class="held" aria-labelledby="held-title">
		<h2 class="stencil" id="held-title">
			Collecte <span>{held.length} envoi{held.length > 1 ? 's' : ''} à confirmer</span>
		</h2>
		{#each held as p (p.id)}
			<div class="held-row">
				<div>
					<b>{p.name}</b>
					<span class="mono"
						>{p.files.length} colis · {[...new Set(p.files.map((f) => f.hoster))].join(', ')}</span
					>
				</div>
				<div class="held-actions">
					<button
						class="btn btn-primary"
						type="button"
						disabled={confirming === p.id}
						onclick={() => confirmPackage(p.id)}>Expédier</button
					>
					<button class="btn btn-ghost" type="button" onclick={() => refusePackage(p.id, p.name)}
						>Refuser</button
					>
				</div>
			</div>
		{/each}
	</section>
{/if}

{#if queue.loaded && queue.files.length === 0}
	<section class="empty" aria-labelledby="empty-title">
		<span class="stencil" id="empty-title">Quai vide</span>
		<p>
			Aucun colis en attente. Colle des liens dans un nouvel envoi, ou active la collecte depuis ton
			navigateur.
		</p>
		<a class="btn btn-primary" href={resolve('/(app)/shipments/new')}>+ Nouvel envoi</a>
	</section>
{:else if queue.loaded}
	<section aria-label="Portes de quai" class="doors">
		{#each doors as file, i (file?.id ?? `libre-${i}`)}
			<Door index={i + 1} {file} />
		{/each}
	</section>

	<div class="stages-wrap">
		<div class="stages">
			{#each stages as stage (stage.id)}
				{@const list = byStage[stage.id]}
				<section
					class="stage"
					class:hot={stage.id === 'transit' && list.length > 0}
					class:bad={stage.id === 'returns'}
					aria-label={stage.label}
				>
					<h2><span>{stage.label}</span><span>{list.length}</span></h2>
					{#each list.slice(0, MAX_PER_STAGE) as file (file.id)}
						<ParcelCard {file} />
					{:else}
						<div class="none">-</div>
					{/each}
					{#if list.length > MAX_PER_STAGE}
						<div class="none">… et {list.length - MAX_PER_STAGE} autres</div>
					{/if}
				</section>
			{/each}
		</div>
	</div>
{/if}

<style>
	.band {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 6px 22px;
		background: var(--accent);
		color: var(--accent-ink);
		padding: 9px 16px;
		font-weight: 600;
		font-size: 14px;
	}
	.band b {
		font-weight: 800;
	}
	.band.closed {
		background: var(--hazard);
	}
	.band.closed > :not(.toggle) {
		background: var(--accent);
		padding: 0 6px;
	}
	.toggle {
		margin-left: auto;
		font: 700 13px var(--font-body);
		background: var(--accent-ink);
		color: var(--accent);
		border: 0;
		border-radius: var(--r);
		padding: 6px 12px;
		cursor: pointer;
	}
	.held {
		border: 2px solid var(--info);
		background: var(--surface);
		padding: 14px 16px;
		display: flex;
		flex-direction: column;
		gap: 10px;
	}
	.held h2 {
		margin: 0;
		font-size: 24px;
		display: flex;
		gap: 12px;
		align-items: baseline;
		flex-wrap: wrap;
	}
	.held h2 span {
		font-family: var(--font-mono);
		font-size: 12px;
		font-weight: 400;
		text-transform: none;
		color: var(--info);
	}
	.held-row {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 12px;
		flex-wrap: wrap;
		border-top: 1px solid var(--line);
		padding-top: 10px;
	}
	.held-row b {
		display: block;
	}
	.held-row .mono {
		color: var(--text-2);
	}
	.held-actions {
		display: flex;
		gap: 6px;
	}
	.empty {
		border: 2px dashed var(--line-2);
		padding: 32px 22px;
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 10px;
		text-align: center;
	}
	.empty .stencil {
		font-size: var(--fs-h2);
	}
	.empty p {
		margin: 0;
		color: var(--text-2);
		font-size: 14px;
		max-width: 40ch;
	}
	.doors {
		display: grid;
		grid-template-columns: repeat(4, minmax(0, 1fr));
		gap: 12px;
	}
	.stages-wrap {
		overflow-x: auto;
	}
	.stages {
		display: grid;
		grid-template-columns: repeat(5, minmax(190px, 1fr));
		gap: 10px;
		min-width: 980px;
		align-items: start;
	}
	.stage {
		display: flex;
		flex-direction: column;
		gap: 8px;
		min-width: 0;
	}
	.stage h2 {
		margin: 0;
		display: flex;
		justify-content: space-between;
		font-family: var(--font-mono);
		font-size: 12px;
		font-weight: 700;
		text-transform: uppercase;
		letter-spacing: 0.06em;
		padding-bottom: 6px;
		border-bottom: 2px solid var(--text-3);
		color: var(--text-2);
	}
	.stage.hot h2 {
		border-color: var(--accent);
		color: var(--accent-text);
	}
	.stage.bad h2 {
		border-color: var(--err);
		color: var(--err);
	}
	.none {
		border: 1px dashed var(--line-2);
		padding: 14px;
		font-size: 12px;
		color: var(--text-3);
		text-align: center;
	}
	@media (max-width: 760px) {
		.doors {
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}
	}
</style>
