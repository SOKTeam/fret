<script lang="ts">
	import ScreenTitle from '#lib/components/ScreenTitle.svelte';

	const stages = ['À quai', 'En transit', 'Livré', 'Déballé', 'Retours'];
</script>

<svelte:head><title>Le quai · Fret</title></svelte:head>

<ScreenTitle title="Le quai" subtitle="Aucun colis à quai" />

<section class="empty" aria-labelledby="empty-title">
	<span class="stencil" id="empty-title">Quai vide</span>
	<p>
		Aucun colis en attente. Colle des liens dans un nouvel envoi, ou active la collecte depuis ton
		navigateur.
	</p>
	<button class="btn btn-primary" type="button" disabled>+ Nouvel envoi</button>
	<span class="mono soon">Les envois arrivent avec la version 0.2</span>
</section>

<div class="stages" aria-hidden="true">
	{#each stages as stage, i (stage)}
		<div class="stage" class:bad={i === stages.length - 1}>
			<h2><span>{stage}</span><span>0</span></h2>
			<div class="none">-</div>
		</div>
	{/each}
</div>

<style>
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
	.soon {
		color: var(--text-3);
	}
	.stages {
		display: grid;
		grid-template-columns: repeat(5, minmax(0, 1fr));
		gap: 10px;
		opacity: 0.6;
	}
	.stage h2 {
		margin: 0 0 8px;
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
		.stages {
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}
	}
</style>
