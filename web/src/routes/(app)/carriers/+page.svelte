<script lang="ts">
	import { onMount } from 'svelte';
	import {
		api,
		ApiError,
		type AccountView,
		type CarrierView,
		type CarriersResponse
	} from '#lib/api.ts';
	import ScreenTitle from '#lib/components/ScreenTitle.svelte';
	import CarrierCard from '#lib/components/CarrierCard.svelte';

	let data = $state<CarriersResponse | null>(null);
	let error = $state('');

	async function load() {
		try {
			data = await api.get<CarriersResponse>('/carriers');
			error = '';
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Transporteurs illisibles.';
		}
	}
	onMount(load);

	// Identité de chaque service : couleur de bande, sigle, où trouver la clé.
	const brand: Record<string, { color: string; short: string; help: string }> = {
		alldebrid: {
			color: '#ffc400',
			short: 'AD',
			help: 'Clé à créer sur alldebrid.com, rubrique « Clés API » de ton compte.'
		},
		realdebrid: {
			color: '#3dbe74',
			short: 'RD',
			help: 'Jeton privé sur real-debrid.com/apitoken.'
		},
		'1fichier': {
			color: '#ff8a3d',
			short: '1F',
			help: 'Clé d’API dans les paramètres de ton compte 1fichier (réservée aux abonnés). Sans clé, Fret utilise le mode gratuit.'
		}
	};
	const brandOf = (c: CarrierView) =>
		brand[c.name] ?? { color: '#a3a199', short: c.title.slice(0, 2).toUpperCase(), help: '' };

	const date = (iso: string | null) =>
		iso
			? new Date(iso).toLocaleDateString('fr-FR', {
					day: 'numeric',
					month: 'short',
					year: 'numeric'
				})
			: '-';

	type Tone = 'ok' | 'ko' | 'quai' | 'customs' | 'notice';
	function accountStamp(a?: AccountView): { stamp: string; tone: Tone; sub: string } {
		if (!a) return { stamp: 'Sans compte', tone: 'quai', sub: 'Aucun compte' };
		if (!a.enabled) return { stamp: 'Désactivé', tone: 'quai', sub: 'Compte désactivé' };
		switch (a.status) {
			case 'ok':
				return { stamp: 'Agréé', tone: 'ok', sub: 'Compte premium' };
			case 'free':
				return { stamp: 'Non premium', tone: 'notice', sub: 'Compte sans abonnement' };
			case 'expired':
				return { stamp: 'Expiré', tone: 'ko', sub: 'Abonnement échu' };
			case 'invalid':
				return { stamp: 'Refusé', tone: 'ko', sub: 'Clé refusée' };
			case 'error':
				return { stamp: 'Injoignable', tone: 'notice', sub: 'Vérification impossible' };
			default:
				return { stamp: 'À vérifier', tone: 'quai', sub: 'Compte enregistré' };
		}
	}

	const agreedDebrids = $derived(
		(data?.debrids ?? []).filter((d) => d.accounts.some((a) => a.enabled && a.status === 'ok'))
	);

	function debridFacts(d: CarrierView): [string, string][] {
		const a = d.accounts[0];
		const facts: [string, string][] = [];
		if (a) {
			if (a.expiresAt) facts.push(['Valide jusqu’au', date(a.expiresAt)]);
			if (a.username) facts.push(['Compte', a.username]);
			if (a.detail) facts.push(['Info', a.detail]);
			if (a.keyHint) facts.push(['Clé', a.keyHint]);
		} else {
			facts.push(['Rôle', 'débride les liens des hébergeurs pris en charge']);
		}
		if (d.hosts) facts.push(['Hébergeurs couverts', String(d.hosts)]);
		return facts;
	}

	function hosterView(h: CarrierView) {
		const a = h.accounts[0];
		const st = accountStamp(a);
		if ((!a || st.tone !== 'ok') && agreedDebrids.length) {
			return { ...st, stamp: 'Via transitaire', tone: 'customs' as Tone };
		}
		return st;
	}

	function hosterFacts(h: CarrierView): [string, string][] {
		const a = h.accounts[0];
		const premium = a?.enabled && a.status === 'ok';
		const facts: [string, string][] = [];
		if (premium) {
			if (a!.expiresAt) facts.push(['Valide jusqu’au', date(a!.expiresAt)]);
			if (a!.username) facts.push(['Compte', a!.username]);
			facts.push(['Portes', 'sans limite']);
		} else if (agreedDebrids.length) {
			facts.push(['Transitaire', agreedDebrids.map((d) => d.title).join(', ')]);
			facts.push(['Portes', 'sans limite']);
		} else {
			facts.push([
				'Portes',
				h.freeSlots ? `${h.freeSlots} à la fois sans abonnement` : 'sans limite'
			]);
			facts.push(['Douane', 'attente imposée entre deux colis']);
		}
		facts.push(['Domaines', String(h.domains?.length ?? 0)]);
		return facts;
	}
</script>

<svelte:head><title>Transporteurs · Fret</title></svelte:head>

<ScreenTitle
	title="Transporteurs"
	subtitle="Les hébergeurs qui acheminent tes colis, et les transitaires qui les débloquent."
/>

{#if error}<p class="alert" role="alert">{error}</p>{/if}

{#if data}
	<section class="carriers" aria-labelledby="h-deb">
		<h2 class="stencil" id="h-deb">
			Transitaires <span>services debrid · utilisés en priorité</span>
		</h2>
		<div class="cgrid two">
			{#each data.debrids as d (d.name)}
				{@const st = accountStamp(d.accounts[0])}
				<CarrierCard
					carrier={d}
					color={brandOf(d).color}
					short={brandOf(d).short}
					subtitle={st.sub}
					stamp={st.stamp}
					tone={st.tone}
					facts={debridFacts(d)}
					keyHelp={brandOf(d).help}
					onchange={load}
				/>
			{/each}
		</div>
	</section>

	<section class="carriers" aria-labelledby="h-car">
		<h2 class="stencil" id="h-car">
			Transporteurs <span>hébergeurs reconnus · {data.hosters.length}</span>
		</h2>
		<div class="cgrid">
			{#each data.hosters as h (h.name)}
				{@const st = hosterView(h)}
				<CarrierCard
					carrier={h}
					color={brandOf(h).color}
					short={brandOf(h).short}
					subtitle={st.sub}
					stamp={st.stamp}
					tone={st.tone}
					facts={hosterFacts(h)}
					keyHelp={brandOf(h).help}
					onchange={load}
				/>
			{/each}
			<article class="direct">
				<div class="nm"><i aria-hidden="true">↓</i><b class="stencil">Liens directs</b></div>
				<span class="stamp">Ouvert</span>
				<p>
					Tout lien http(s) qui mène directement à un fichier. Les autres hébergeurs passent par un
					transitaire.
				</p>
			</article>
		</div>
	</section>
{/if}

<style>
	.carriers h2 {
		margin: 0 0 12px;
		font-size: 28px;
		display: flex;
		justify-content: space-between;
		align-items: baseline;
		gap: 10px;
		flex-wrap: wrap;
	}
	.carriers h2 span {
		font-family: var(--font-mono);
		font-size: 12px;
		font-weight: 400;
		color: var(--text-2);
		text-transform: none;
	}
	.cgrid {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 12px;
		align-items: start;
	}
	.cgrid.two {
		grid-template-columns: repeat(2, minmax(0, 1fr));
	}
	.direct {
		background: var(--surface);
		border: 1px solid var(--line);
		border-top: 6px solid var(--text-3);
		padding: 14px;
		display: flex;
		flex-direction: column;
		gap: 10px;
		position: relative;
	}
	.direct .nm {
		display: flex;
		align-items: center;
		gap: 10px;
	}
	.direct .nm i {
		width: 34px;
		height: 34px;
		display: grid;
		place-items: center;
		background: var(--text-3);
		color: #111213;
		font-weight: 900;
		font-style: normal;
	}
	.direct .nm b {
		font-size: 24px;
		line-height: 1;
	}
	.direct .stamp {
		position: absolute;
		right: 14px;
		top: 18px;
		font-size: 15px;
		color: var(--ok);
	}
	.direct p {
		margin: 0;
		font-size: 13px;
		color: var(--text-2);
	}
	@media (max-width: 980px) {
		.cgrid {
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}
	}
	@media (max-width: 640px) {
		.cgrid,
		.cgrid.two {
			grid-template-columns: minmax(0, 1fr);
		}
	}
</style>
