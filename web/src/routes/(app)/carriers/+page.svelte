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
	import { errorMessage } from '#lib/errors.ts';
	import { day, NONE } from '#lib/format.ts';
	import { t, type Key } from '#lib/i18n/index.svelte.ts';
	import CarrierCard from '#lib/components/CarrierCard.svelte';

	let data = $state<CarriersResponse | null>(null);
	let error = $state('');

	async function load() {
		try {
			data = await api.get<CarriersResponse>('/carriers');
			error = '';
		} catch (err) {
			error = err instanceof ApiError ? errorMessage(err) : t('error.generic');
		}
	}
	onMount(load);

	// Identity of each service: band colour, initials, where to find the key.
	// noFree: the carrier has no free mode Fret can use (an account or a forwarder is needed).
	// customs: its free mode imposes a wait between two parcels.
	type Brand = { color: string; short: string; help: Key; noFree?: boolean; customs?: boolean };
	const brand: Record<string, Brand> = {
		alldebrid: { color: '#ffc400', short: 'AD', help: 'carrier.help.alldebrid' },
		realdebrid: { color: '#3dbe74', short: 'RD', help: 'carrier.help.realdebrid' },
		'1fichier': { color: '#ff8a3d', short: '1F', help: 'carrier.help.1fichier', customs: true },
		rapidgator: { color: '#c77dff', short: 'RG', help: 'carrier.help.rapidgator', noFree: true },
		mega: { color: '#e5343a', short: 'MG', help: 'carrier.help.mega' },
		googledrive: { color: '#34a853', short: 'GD', help: 'carrier.help.public' },
		dropbox: { color: '#3d7eff', short: 'DB', help: 'carrier.help.public' },
		mediafire: { color: '#7cc4ff', short: 'MF', help: 'carrier.help.public' },
		pixeldrain: { color: '#2bb4a0', short: 'PD', help: 'carrier.help.pixeldrain' },
		wetransfer: { color: '#ff6fb5', short: 'WT', help: 'carrier.help.public' }
	};
	const brandOf = (c: CarrierView) => {
		const b = brand[c.name];
		return b
			? { ...b, help: t(b.help) }
			: { color: '#a3a199', short: c.title.slice(0, 2).toUpperCase(), help: '' };
	};

	const date = (iso: string | null) => (iso ? day(iso) : NONE);

	type Tone = 'ok' | 'ko' | 'dock' | 'customs' | 'notice';
	function accountStamp(a?: AccountView): { stamp: string; tone: Tone; sub: string } {
		const s = (id: string, tone: Tone) => ({
			stamp: t(`account.${id}.stamp` as Key),
			sub: t(`account.${id}.sub` as Key),
			tone
		});
		if (!a) return s('none', 'dock');
		if (!a.enabled) return s('disabled', 'dock');
		switch (a.status) {
			case 'ok':
				return s('ok', 'ok');
			case 'free':
				return s('free', 'notice');
			case 'expired':
				return s('expired', 'ko');
			case 'invalid':
				return s('invalid', 'ko');
			case 'error':
				return s('error', 'notice');
			default:
				return s('unknown', 'dock');
		}
	}

	const agreedDebrids = $derived(
		(data?.debrids ?? []).filter((d) => d.accounts.some((a) => a.enabled && a.status === 'ok'))
	);

	function debridFacts(d: CarrierView): [string, string][] {
		const a = d.accounts[0];
		const facts: [string, string][] = [];
		if (a) {
			if (a.expiresAt) facts.push([t('carrier.validUntil'), date(a.expiresAt)]);
			if (a.username) facts.push([t('carrier.account'), a.username]);
			if (a.detail) facts.push([t('carrier.info'), a.detail]);
			if (a.keyHint) facts.push([t('carrier.key'), a.keyHint]);
		} else {
			facts.push([t('carrier.role'), t('carrier.roleDebrid')]);
		}
		if (d.hosts) facts.push([t('carrier.hostsCovered'), String(d.hosts)]);
		return facts;
	}

	function hosterView(h: CarrierView) {
		const a = h.accounts[0];
		const st =
			h.credentials === 'none'
				? { stamp: t('carrier.public'), tone: 'ok' as Tone, sub: t('carrier.publicSub') }
				: accountStamp(a);
		if ((!a || st.tone !== 'ok') && agreedDebrids.length) {
			return { ...st, stamp: t('carrier.viaForwarder'), tone: 'customs' as Tone };
		}
		return st;
	}

	function hosterFacts(h: CarrierView): [string, string][] {
		const a = h.accounts[0];
		const premium = a?.enabled && a.status === 'ok';
		const facts: [string, string][] = [];
		if (premium) {
			if (a!.expiresAt) facts.push([t('carrier.validUntil'), date(a!.expiresAt)]);
			if (a!.username) facts.push([t('carrier.account'), a!.username]);
			facts.push([t('carrier.doors'), t('carrier.unlimited')]);
		} else if (agreedDebrids.length) {
			facts.push([t('label.forwarder'), agreedDebrids.map((d) => d.title).join(', ')]);
			facts.push([t('carrier.doors'), t('carrier.unlimited')]);
		} else if (brand[h.name]?.noFree) {
			facts.push([t('carrier.doors'), t('carrier.accountNeeded')]);
		} else {
			facts.push([
				t('carrier.doors'),
				h.freeSlots ? t('carrier.freeSlots', { n: h.freeSlots }) : t('carrier.unlimited')
			]);
			if (brand[h.name]?.customs) facts.push([t('carrier.customs'), t('carrier.customsHint')]);
		}
		if (h.folders) facts.push([t('carrier.folders'), t('carrier.foldersHint')]);
		facts.push([t('carrier.domains'), String(h.domains?.length ?? 0)]);
		return facts;
	}
</script>

<svelte:head><title>{t('nav.carriers')} · Fret</title></svelte:head>

<ScreenTitle title={t('nav.carriers')} subtitle={t('carrier.subtitle')} />

{#if error}<p class="alert" role="alert">{error}</p>{/if}

{#if data}
	<section class="carriers" aria-labelledby="h-deb">
		<h2 class="stencil" id="h-deb">
			{t('carrier.forwarders')} <span>{t('carrier.forwardersHint')}</span>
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
			{t('nav.carriers')} <span>{t('carrier.hostersHint', { n: data.hosters.length })}</span>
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
				<div class="nm">
					<i aria-hidden="true">↓</i><b class="stencil">{t('carrier.direct')}</b>
				</div>
				<span class="stamp">{t('carrier.open')}</span>
				<p>{t('carrier.directHint')}</p>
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
		font-weight: 700;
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
