<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import {
		api,
		ApiError,
		type ApiToken,
		type CollectSettings,
		type CreatedToken,
		type Health,
		type QueueSettings,
		type ScheduleWindow,
		type UnpackSettings
	} from '#lib/api.ts';
	import { setAuthState } from '#lib/auth.ts';
	import { errorMessage } from '#lib/errors.ts';
	import { dateTime, NONE, rateUnit } from '#lib/format.ts';
	import { i18n, t, type Key, type Lang } from '#lib/i18n/index.svelte.ts';
	import { theme, type ThemeChoice } from '#lib/theme.svelte.ts';
	import ScreenTitle from '#lib/components/ScreenTitle.svelte';
	import Toggle from '#lib/components/Toggle.svelte';
	import HoursWeek from '#lib/components/HoursWeek.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const protectedByPassword = $derived(data.auth.mode === 'password');
	const message = (err: unknown) =>
		err instanceof ApiError ? errorMessage(err) : t('error.generic');

	const themes: ThemeChoice[] = ['dark', 'light', 'auto'];
	const langs: { value: Lang; label: string }[] = [
		{ value: 'fr', label: 'Français' },
		{ value: 'en', label: 'English' }
	];

	let version = $state('');
	onMount(async () => {
		version = (await api.get<Health>('/health').catch(() => null))?.version ?? '';
		await loadTokens();
	});

	// ---------- The dock: gauge, doors, segments, open: each change applies at once ----------
	const MB = 1_000_000;
	let saved = $state<QueueSettings | null>(null); // as the server last answered
	let qError = $state('');
	let qStatus = $state(''); // "saved" message, per section

	onMount(async () => {
		try {
			saved = await api.get<QueueSettings>('/settings/queue');
			schedule = (saved.schedule ?? []).map(withMB);
		} catch (err) {
			qError = message(err);
		}
	});

	async function patchQueue(patch: Partial<QueueSettings>, where: string) {
		if (!saved) return;
		const before = saved;
		saved = { ...saved, ...patch }; // optimistic
		qError = '';
		try {
			// The hours being edited are not sent: they have their own save button.
			saved = await api.put<QueueSettings>('/settings/queue', {
				...before,
				...patch,
				schedule: before.schedule
			});
			flash(where);
		} catch (err) {
			saved = before;
			qError = message(err);
		}
	}

	let flashTimer: ReturnType<typeof setTimeout> | undefined;
	function flash(where: string) {
		qStatus = where;
		clearTimeout(flashTimer);
		flashTimer = setTimeout(() => (qStatus = ''), 2000);
	}

	// Gauge: presets in MB/s, 0 = no limit; any other value shows in the "other" tile.
	const presets = [20, 40, 80, 120];
	const gaugeMB = $derived(saved ? Math.round((saved.speedLimit / MB) * 10) / 10 : 0);
	const custom = $derived(saved !== null && gaugeMB !== 0 && !presets.includes(gaugeMB));
	let customMB = $state<number | null>(null);
	let editingCustom = $state(false);
	const setGauge = (mb: number) => patchQueue({ speedLimit: Math.round(mb * MB) }, 'gauge');
	function commitCustom(e: SubmitEvent) {
		e.preventDefault();
		if (customMB && customMB > 0) setGauge(customMB);
		editingCustom = false;
	}
	const gaugeLabel = $derived(gaugeMB ? `${gaugeMB} ${rateUnit()}` : t('band.unlimited'));

	// Doors: 1 to 12 shown (the server accepts up to 20: a larger value gets its own tile).
	const doorTiles = $derived.by(() => {
		const n = Array.from({ length: 12 }, (_, i) => i + 1);
		if (saved && saved.slots > 12) n.push(saved.slots);
		return n;
	});

	let segTimer: ReturnType<typeof setTimeout> | undefined;
	function stepSegments(delta: number) {
		if (!saved) return;
		const n = Math.min(16, Math.max(1, saved.segments + delta));
		if (n === saved.segments) return;
		saved = { ...saved, segments: n };
		clearTimeout(segTimer);
		segTimer = setTimeout(() => patchQueue({ segments: n }, 'doors'), 400);
	}

	// ---------- Warehouse: delay before a delivered shipment leaves the dock ----------
	const storeChoices = [0, 1, 6, 24, 72, 168];
	const storeOptions = $derived(
		saved && !storeChoices.includes(saved.storeAfter)
			? [...storeChoices, saved.storeAfter].sort((a, b) => a - b)
			: storeChoices
	);
	const storeLabel = (h: number) =>
		h === 0
			? t('settings.storeNever')
			: h % 24 === 0
				? t('settings.storeDays', { n: h / 24 })
				: t('settings.storeHours', { n: h });

	// ---------- Dock hours: edited locally, previewed on the week, saved with a button ----------
	type EditWindow = ScheduleWindow & { speedMB: number };
	const withMB = (w: ScheduleWindow): EditWindow => ({
		...w,
		speedMB: Math.round((w.speedLimit / MB) * 10) / 10 || 2
	});
	let schedule = $state<EditWindow[]>([]);
	let hError = $state('');
	let hBusy = $state(false);

	const days = [1, 2, 3, 4, 5, 6, 7];
	const dayShort = (d: number) => t(`day.short.${d}` as Key);
	const dayLong = (d: number) => t(`day.long.${d}` as Key);
	const toWire = (w: EditWindow): ScheduleWindow => ({
		days: w.days,
		start: w.start,
		end: w.end,
		action: w.action,
		speedLimit: w.action === 'limit' ? Math.round((w.speedMB || 0) * MB) : 0
	});
	const preview = $derived(schedule.map(toWire));
	const hoursDirty = $derived(
		saved !== null && JSON.stringify(preview) !== JSON.stringify(saved.schedule ?? [])
	);

	function addWindow() {
		schedule.push({
			days: [1, 2, 3, 4, 5, 6, 7],
			start: '01:00',
			end: '07:00',
			action: 'night',
			speedLimit: 0,
			speedMB: 2
		});
	}
	function toggleDay(w: ScheduleWindow, d: number) {
		w.days = w.days.includes(d) ? w.days.filter((x) => x !== d) : [...w.days, d].sort();
	}

	async function saveHours(e: SubmitEvent) {
		e.preventDefault();
		if (!saved) return;
		hBusy = true;
		hError = '';
		try {
			saved = await api.put<QueueSettings>('/settings/queue', { ...saved, schedule: preview });
			schedule = (saved.schedule ?? []).map(withMB);
			flash('hours');
		} catch (err) {
			hError = message(err);
		} finally {
			hBusy = false;
		}
	}

	// ---------- Collection and unpacking: switches apply at once ----------
	let collect = $state<CollectSettings | null>(null);
	let unpackSet = $state<UnpackSettings | null>(null);
	let passwordsText = $state('');
	let pError = $state('');

	onMount(async () => {
		try {
			collect = await api.get<CollectSettings>('/settings/collect');
			unpackSet = await api.get<UnpackSettings>('/settings/unpack');
			passwordsText = unpackSet.passwords.join('\n');
		} catch (err) {
			pError = message(err);
		}
	});

	async function patchCollect(patch: Partial<CollectSettings>) {
		if (!collect) return;
		const before = collect;
		collect = { ...collect, ...patch };
		pError = '';
		try {
			collect = await api.put<CollectSettings>('/settings/collect', {
				enabled: collect.enabled,
				confirm: collect.confirm
			});
			flash('post');
		} catch (err) {
			collect = before;
			pError = message(err);
		}
	}

	async function patchUnpack(patch: Partial<UnpackSettings>) {
		if (!unpackSet) return;
		const before = unpackSet;
		unpackSet = { ...unpackSet, ...patch };
		pError = '';
		try {
			unpackSet = await api.put<UnpackSettings>('/settings/unpack', {
				auto: unpackSet.auto,
				deleteArchives: unpackSet.deleteArchives,
				passwords: unpackSet.passwords
			});
			passwordsText = unpackSet.passwords.join('\n');
			flash('post');
		} catch (err) {
			unpackSet = before;
			pError = message(err);
		}
	}
	const passwordsDirty = $derived(
		unpackSet !== null &&
			passwordsText
				.split('\n')
				.map((p) => p.trim())
				.filter(Boolean)
				.join('\n') !== unpackSet.passwords.join('\n')
	);
	function savePasswords(e: SubmitEvent) {
		e.preventDefault();
		patchUnpack({ passwords: passwordsText.split('\n') });
	}

	// ---------- Password ----------
	let current = $state('');
	let next = $state('');
	let pwError = $state('');
	let pwBusy = $state(false);

	async function changePassword(e: SubmitEvent) {
		e.preventDefault();
		pwBusy = true;
		pwError = '';
		try {
			await api.post('/auth/password', { current, next });
			// Every session is closed: back to the access screen.
			setAuthState(null);
			await goto(resolve('/(gate)/login'), { replaceState: true });
		} catch (err) {
			pwError = message(err);
		} finally {
			pwBusy = false;
		}
	}

	// ---------- API tokens ----------
	let tokens = $state<ApiToken[]>([]);
	let tokenName = $state('');
	let tokenError = $state('');
	let created = $state<CreatedToken | null>(null);
	let copied = $state(false);

	async function loadTokens() {
		try {
			tokens = (await api.get<{ tokens: ApiToken[] }>('/tokens')).tokens;
		} catch (err) {
			tokenError = message(err);
		}
	}

	async function createToken(e: SubmitEvent) {
		e.preventDefault();
		tokenError = '';
		copied = false;
		try {
			created = await api.post<CreatedToken>('/tokens', { name: tokenName });
			tokenName = '';
			await loadTokens();
		} catch (err) {
			tokenError = message(err);
		}
	}

	async function revoke(tok: ApiToken) {
		if (!confirm(t('tokens.revokeConfirm', { name: tok.name }))) return;
		try {
			await api.delete(`/tokens/${tok.id}`);
			if (created?.token.id === tok.id) created = null;
			await loadTokens();
		} catch (err) {
			tokenError = message(err);
		}
	}

	async function copySecret() {
		if (!created) return;
		try {
			await navigator.clipboard.writeText(created.secret);
			copied = true;
		} catch {
			copied = false;
		}
	}

	const when = (iso: string | null) => (iso ? dateTime(iso) : t('common.never'));
</script>

<svelte:head><title>{t('nav.settings')} · Fret</title></svelte:head>

<ScreenTitle title={t('nav.settings')} subtitle={t('settings.subtitle')} />

{#snippet head(id: string, title: string, sub: string, where: string)}
	<h2 class="stencil" {id}>
		{title}
		<span>
			{#if qStatus === where}<b class="ok-msg" role="status">{t('common.saved')}</b>{/if}
			{sub}
		</span>
	</h2>
{/snippet}

<div class="set">
	{#if qError}<p class="alert" role="alert">{qError}</p>{/if}

	{#if saved}
		<!-- Gauge -->
		<section aria-labelledby="s-gauge">
			{@render head('s-gauge', t('settings.gaugeTitle'), t('settings.gaugeSub'), 'gauge')}
			<div class="gauge" role="radiogroup" aria-labelledby="s-gauge">
				{#each presets as mb (mb)}
					<button
						type="button"
						role="radio"
						aria-checked={gaugeMB === mb}
						onclick={() => setGauge(mb)}
					>
						<b>{mb}</b><span
							>{rateUnit()}{mb === presets[0] ? ` · ${t('settings.gaugeDiscreet')}` : ''}</span
						>
					</button>
				{/each}
				<button type="button" role="radio" aria-checked={gaugeMB === 0} onclick={() => setGauge(0)}>
					<b>∞</b><span>{t('settings.gaugeNoLimit')}</span>
				</button>
				{#if editingCustom}
					<form class="custom" onsubmit={commitCustom}>
						<label class="sr-only" for="g-custom">{t('settings.gaugeOther')} ({rateUnit()})</label>
						<!-- svelte-ignore a11y_autofocus -->
						<input
							id="g-custom"
							class="input"
							type="number"
							min="0.1"
							step="0.1"
							autofocus
							bind:value={customMB}
							onblur={() => (editingCustom = false)}
						/>
						<span>{rateUnit()} · ↵</span>
					</form>
				{:else}
					<button
						type="button"
						role="radio"
						aria-checked={custom}
						onclick={() => {
							customMB = custom ? gaugeMB : null;
							editingCustom = true;
						}}
					>
						<b>{custom ? gaugeMB : '…'}</b><span>{rateUnit()} · {t('settings.gaugeOther')}</span>
					</button>
				{/if}
			</div>
		</section>

		<!-- Dock doors -->
		<section aria-labelledby="s-doors">
			{@render head('s-doors', t('settings.doorsTitle'), t('settings.doorsSub'), 'doors')}
			<div class="door-pick" role="radiogroup" aria-labelledby="s-doors">
				{#each doorTiles as n (n)}
					<button
						type="button"
						role="radio"
						aria-checked={saved.slots === n}
						aria-label={t('settings.doorsCount', { n })}
						class:on={n <= saved.slots}
						onclick={() => patchQueue({ slots: n }, 'doors')}
					>
						<i aria-hidden="true"></i>{n}
					</button>
				{/each}
			</div>
			<div class="kvrow">
				<div>
					<b id="seg-l">{t('settings.segments')}</b><span>{t('settings.segmentsHint')}</span>
				</div>
				<div class="stepper" role="group" aria-labelledby="seg-l">
					<button
						type="button"
						aria-label={t('settings.less')}
						disabled={saved.segments <= 1}
						onclick={() => stepSegments(-1)}>−</button
					>
					<output class="mono">{saved.segments}</output>
					<button
						type="button"
						aria-label={t('settings.more')}
						disabled={saved.segments >= 16}
						onclick={() => stepSegments(1)}>+</button
					>
				</div>
			</div>
			<div class="kvrow">
				<div>
					<b>{t('settings.dockOpenRow')}</b><span
						>{saved.open ? t('settings.dockOpenHint') : t('settings.dockClosedHint')}</span
					>
				</div>
				<Toggle
					checked={saved.open}
					label={t('settings.dockOpenRow')}
					onchange={(v) => patchQueue({ open: v }, 'doors')}
				/>
			</div>
		</section>

		<!-- Dock hours -->
		<section aria-labelledby="s-hours">
			{@render head('s-hours', t('settings.schedule'), t('settings.hoursSub'), 'hours')}
			<HoursWeek schedule={preview} {gaugeLabel} />
			<p class="hint">{t('settings.scheduleHint')}</p>
			<form class="windows" onsubmit={saveHours}>
				{#each schedule as w, i (i)}
					<div class="window">
						<div class="days" role="group" aria-label={t('settings.days')}>
							{#each days as d (d)}
								<button
									type="button"
									aria-pressed={w.days.includes(d)}
									title={dayLong(d)}
									aria-label={dayLong(d)}
									onclick={() => toggleDay(w, d)}>{dayShort(d)}</button
								>
							{/each}
						</div>
						<label class="time">
							<span class="sr-only">{t('settings.from')}</span>
							<input class="input" type="time" required bind:value={w.start} />
						</label>
						<span class="arrow" aria-hidden="true">→</span>
						<label class="time">
							<span class="sr-only">{t('settings.to')}</span>
							<input class="input" type="time" required bind:value={w.end} />
						</label>
						<label>
							<span class="sr-only">{t('settings.action')}</span>
							<select class="input" bind:value={w.action}>
								<option value="night">{t('settings.action.night')}</option>
								<option value="limit">{t('settings.action.limit')}</option>
								<option value="close">{t('settings.action.close')}</option>
							</select>
						</label>
						{#if w.action === 'limit'}
							<label class="mb">
								<span class="sr-only">{t('settings.gaugeTitle')} ({rateUnit()})</span>
								<input class="input" type="number" min="0.1" step="0.1" bind:value={w.speedMB} />
								<span class="mono">{rateUnit()}</span>
							</label>
						{/if}
						<button class="btn btn-ghost danger" type="button" onclick={() => schedule.splice(i, 1)}
							>{t('common.delete')}</button
						>
					</div>
				{/each}
				<div class="row">
					<button class="btn btn-ghost" type="button" onclick={addWindow}
						>+ {t('settings.addWindow')}</button
					>
					<button class="btn btn-secondary" type="submit" disabled={hBusy || !hoursDirty}
						>{t('settings.saveHours')}</button
					>
					{#if hoursDirty}<span class="mono dirty">{t('settings.unsaved')}</span>{/if}
				</div>
				{#if hError}<p class="alert" role="alert">{hError}</p>{/if}
			</form>
		</section>
	{/if}

	<!-- Warehouse -->
	{#if saved}
		<section aria-labelledby="s-store">
			{@render head('s-store', t('nav.warehouse'), t('settings.storeSub'), 'store')}
			<div class="kvrow">
				<div>
					<b id="store-l">{t('settings.storeRow')}</b><span
						>{saved.storeAfter ? t('settings.storeHint') : t('settings.storeHintNever')}</span
					>
				</div>
			</div>
			<div class="periods" role="radiogroup" aria-labelledby="store-l">
				{#each storeOptions as h (h)}
					<button
						type="button"
						role="radio"
						aria-checked={saved.storeAfter === h}
						onclick={() => patchQueue({ storeAfter: h }, 'store')}>{storeLabel(h)}</button
					>
				{/each}
			</div>
		</section>
	{/if}

	<!-- Collection and unpacking -->
	{#if collect && unpackSet}
		<section aria-labelledby="s-post">
			{@render head('s-post', t('settings.collectUnpack'), '', 'post')}
			<div class="kvrow">
				<div>
					<b>{t('settings.collect')}</b><span
						>{collect.addr
							? t('settings.collectListening', { addr: collect.addr })
							: t('settings.collectOff')}</span
					>
				</div>
				<Toggle
					checked={collect.enabled}
					label={t('settings.collect')}
					onchange={(v) => patchCollect({ enabled: v })}
				/>
			</div>
			<div class="kvrow">
				<div>
					<b>{t('settings.collectConfirmRow')}</b><span>{t('settings.collectWarning')}</span>
				</div>
				<Toggle
					checked={collect.confirm}
					disabled={!collect.enabled}
					label={t('settings.collectConfirmRow')}
					onchange={(v) => patchCollect({ confirm: v })}
				/>
			</div>
			<div class="kvrow">
				<div>
					<b>{t('settings.unpackAutoRow')}</b><span>{t('settings.unpackAutoHint')}</span>
				</div>
				<Toggle
					checked={unpackSet.auto}
					label={t('settings.unpackAutoRow')}
					onchange={(v) => patchUnpack({ auto: v })}
				/>
			</div>
			<div class="kvrow">
				<div>
					<b>{t('settings.unpackDeleteRow')}</b><span>{t('settings.unpackDeleteHint')}</span>
				</div>
				<Toggle
					checked={unpackSet.deleteArchives}
					label={t('settings.unpackDeleteRow')}
					onchange={(v) => patchUnpack({ deleteArchives: v })}
				/>
			</div>
			<form class="kvrow passwords" onsubmit={savePasswords}>
				<div class="field">
					<label for="pw-list"><b>{t('settings.passwords')}</b></label>
					<span>{t('settings.passwordsHint')}</span>
					<textarea
						id="pw-list"
						class="input"
						rows="3"
						spellcheck="false"
						bind:value={passwordsText}
						placeholder={t('settings.passwordsPlaceholder')}></textarea>
				</div>
				<button class="btn btn-secondary" type="submit" disabled={!passwordsDirty}
					>{t('common.save')}</button
				>
			</form>
			{#if pError}<p class="alert" role="alert">{pError}</p>{/if}
		</section>
	{/if}

	<!-- Appearance -->
	<section aria-labelledby="s-theme">
		{@render head('s-theme', t('settings.appearance'), t('settings.appearanceSub'), '')}
		<div class="choice" role="radiogroup" aria-label={t('settings.theme')}>
			{#each themes as th (th)}
				<button
					type="button"
					role="radio"
					aria-checked={theme.choice === th}
					onclick={() => theme.set(th)}
				>
					<b>{t(`theme.${th}` as Key)}</b><span>{t(`theme.${th}.hint` as Key)}</span>
				</button>
			{/each}
		</div>
		<div class="choice two" role="radiogroup" aria-label={t('settings.language')}>
			{#each langs as l (l.value)}
				<button
					type="button"
					role="radio"
					lang={l.value}
					aria-checked={i18n.lang === l.value}
					onclick={() => i18n.set(l.value)}
				>
					<b>{l.label}</b>
				</button>
			{/each}
		</div>
	</section>

	<!-- Access -->
	<section aria-labelledby="s-access">
		{@render head('s-access', t('settings.access'), '', '')}
		{#if protectedByPassword}
			<form class="pw" onsubmit={changePassword}>
				<div class="field">
					<label for="pw-current">{t('settings.currentPassword')}</label>
					<input
						id="pw-current"
						class="input"
						type="password"
						autocomplete="current-password"
						required
						bind:value={current}
					/>
				</div>
				<div class="field">
					<label for="pw-next">{t('settings.newPassword')}</label>
					<input
						id="pw-next"
						class="input"
						type="password"
						autocomplete="new-password"
						minlength="8"
						required
						bind:value={next}
					/>
					<span class="hint">{t('settings.newPasswordHint')}</span>
				</div>
				<div>
					<button class="btn btn-secondary" type="submit" disabled={pwBusy || !current || !next}>
						{t('settings.changePassword')}
					</button>
				</div>
			</form>
			{#if pwError}<p class="alert" role="alert">{pwError}</p>{/if}
		{:else}
			<p class="muted">{t('settings.authDisabled')}</p>
		{/if}
	</section>

	<!-- API tokens -->
	<section aria-labelledby="s-tokens">
		{@render head('s-tokens', t('tokens.title'), '', '')}
		<p class="muted">
			{t('tokens.hint')} <code class="mono">Authorization: Bearer &lt;token&gt;</code>
		</p>

		<form class="inline" onsubmit={createToken}>
			<div class="field">
				<label for="token-name">{t('tokens.name')}</label>
				<input
					id="token-name"
					class="input"
					maxlength="60"
					placeholder={t('tokens.namePlaceholder')}
					bind:value={tokenName}
				/>
			</div>
			<button class="btn btn-secondary" type="submit" disabled={!tokenName.trim()}
				>{t('tokens.create')}</button
			>
		</form>

		{#if created}
			<div class="secret" role="status">
				<p>{t('tokens.created', { name: created.token.name })}</p>
				<div class="row">
					<code class="mono">{created.secret}</code>
					<button class="btn btn-secondary" type="button" onclick={copySecret}>
						{copied ? t('tokens.copied') : t('tokens.copy')}
					</button>
				</div>
			</div>
		{/if}

		{#if tokenError}<p class="alert" role="alert">{tokenError}</p>{/if}

		{#if tokens.length}
			<div class="table-wrap">
				<table>
					<thead>
						<tr>
							<th>{t('tokens.name')}</th><th>{t('tokens.start')}</th><th>{t('tokens.createdAt')}</th
							><th>{t('tokens.lastUsed')}</th><th></th>
						</tr>
					</thead>
					<tbody>
						{#each tokens as tok (tok.id)}
							<tr>
								<td>{tok.name}</td>
								<td class="mono">{tok.prefix}…</td>
								<td class="mono">{when(tok.createdAt)}</td>
								<td class="mono">{when(tok.lastUsedAt)}</td>
								<td>
									<button class="btn btn-ghost" type="button" onclick={() => revoke(tok)}>
										{t('tokens.revoke')}
									</button>
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{:else}
			<p class="muted">{t('tokens.none')}</p>
		{/if}
	</section>

	<!-- About -->
	<section aria-labelledby="s-about">
		{@render head('s-about', t('settings.about'), '', '')}
		<div class="kvrow">
			<div><b>{t('settings.version')}</b></div>
			<span class="mono">{version || NONE}</span>
		</div>
		<div class="kvrow">
			<div><b>{t('settings.accessMode')}</b></div>
			<span>{protectedByPassword ? t('common.password') : t('settings.accessNone')}</span>
		</div>
	</section>
</div>

<style>
	.set {
		display: flex;
		flex-direction: column;
		gap: 34px;
		max-width: 960px;
	}
	section {
		display: flex;
		flex-direction: column;
		gap: 12px;
		min-width: 0;
	}
	h2 {
		margin: 0;
		font-size: var(--fs-h2);
		line-height: 1;
		display: flex;
		justify-content: space-between;
		align-items: baseline;
		gap: 10px;
		flex-wrap: wrap;
		padding-bottom: 8px;
		border-bottom: 3px solid var(--text);
	}
	h2 span {
		font-family: var(--font-body);
		font-weight: 600;
		font-size: 13px;
		color: var(--text-2);
		text-transform: none;
		display: flex;
		gap: 12px;
		align-items: baseline;
	}
	.ok-msg {
		color: var(--ok);
		font-family: var(--font-mono);
		font-weight: 500;
	}
	.muted,
	.hint {
		margin: 0;
		color: var(--text-2);
		font-size: 13px;
	}

	/* Gauge tiles */
	.gauge {
		display: grid;
		grid-template-columns: repeat(6, minmax(0, 1fr));
		gap: 10px;
	}
	.gauge button,
	.gauge .custom {
		font: inherit;
		color: var(--text);
		text-align: left;
		border: 1px solid var(--line-2);
		border-radius: 0;
		padding: 12px;
		background: var(--surface);
		cursor: pointer;
		display: flex;
		flex-direction: column;
		gap: 4px;
		min-width: 0;
	}
	.gauge b {
		display: block;
		font-family: var(--font-stencil);
		font-weight: 900;
		font-size: 34px;
		line-height: 1;
	}
	.gauge span {
		font-size: 12px;
		color: var(--text-2);
	}
	.gauge [aria-checked='true'],
	.gauge .custom {
		border-color: var(--accent);
		box-shadow: 0 0 0 1px var(--accent);
		background: var(--accent-soft);
	}
	.gauge [aria-checked='true'] span {
		color: var(--accent-text);
	}
	.gauge .custom .input {
		font-family: var(--font-stencil);
		font-weight: 900;
		font-size: 26px;
		padding: 0 4px;
		height: 34px;
	}

	/* Dock doors */
	.door-pick {
		display: flex;
		gap: 8px;
		flex-wrap: wrap;
	}
	.door-pick button {
		width: 58px;
		height: 70px;
		border: 1px solid var(--line-2);
		display: flex;
		flex-direction: column;
		justify-content: space-between;
		align-items: center;
		padding: 6px 0;
		font-family: var(--font-stencil);
		font-weight: 900;
		font-size: 20px;
		color: var(--text);
		background: var(--surface);
		cursor: pointer;
	}
	.door-pick i {
		width: 40px;
		height: 30px;
		background: repeating-linear-gradient(180deg, var(--surface-3) 0 5px, var(--line-2) 5px 6px);
	}
	.door-pick .on {
		background: var(--accent);
		color: var(--accent-ink);
		border-color: var(--accent);
	}
	.door-pick .on i {
		background: #111213;
	}
	.door-pick [aria-checked='true'] {
		box-shadow:
			0 0 0 2px var(--bg),
			0 0 0 4px var(--accent);
	}

	/* Rows: label + hint on the left, control on the right */
	.kvrow {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		gap: 14px;
		align-items: center;
		padding: 12px 0;
		border-bottom: 1px solid var(--line);
	}
	.kvrow b {
		display: block;
		font-size: 15px;
	}
	.kvrow span {
		font-size: 13px;
		color: var(--text-2);
	}
	.passwords {
		align-items: end;
	}
	.passwords .field {
		gap: 4px;
	}
	.passwords label {
		text-transform: none;
		letter-spacing: 0;
		font-family: var(--font-body);
		color: var(--text);
	}
	.stepper {
		display: flex;
		align-items: center;
		border: 1px solid var(--line-2);
	}
	.stepper button {
		width: 34px;
		height: 32px;
		border: 0;
		background: var(--surface);
		color: var(--text);
		font: 700 18px var(--font-mono);
		cursor: pointer;
	}
	.stepper button:disabled {
		color: var(--text-3);
		cursor: not-allowed;
	}
	.stepper output {
		min-width: 34px;
		text-align: center;
		font-weight: 700;
	}

	/* Storing delay */
	.periods {
		display: flex;
		flex-wrap: wrap;
		border: 1px solid var(--line-2);
		align-self: flex-start;
	}
	.periods button {
		font: 600 14px var(--font-body);
		padding: 8px 14px;
		border: 0;
		border-right: 1px solid var(--line);
		background: var(--surface);
		color: var(--text-2);
		cursor: pointer;
	}
	.periods button:last-child {
		border-right: 0;
	}
	.periods button[aria-checked='true'] {
		background: var(--accent);
		color: var(--accent-ink);
	}

	/* Dock hours editor */
	.windows {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.window {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px;
		padding: 8px;
		background: var(--surface-2);
		border: 1px solid var(--line);
	}
	.days {
		display: flex;
		gap: 2px;
	}
	.days button {
		font: 700 12px var(--font-mono);
		width: 30px;
		height: 30px;
		border: 1px solid var(--line-2);
		border-radius: var(--r-sm);
		background: transparent;
		color: var(--text-2);
		cursor: pointer;
	}
	.days button[aria-pressed='true'] {
		background: var(--accent);
		color: var(--accent-ink);
		border-color: var(--accent);
	}
	.window .input {
		width: auto;
		padding: 6px 8px;
	}
	.time .input {
		width: 110px;
	}
	.mb {
		display: flex;
		align-items: center;
		gap: 6px;
	}
	.mb .input {
		width: 80px;
	}
	.arrow {
		color: var(--text-3);
	}
	.row {
		display: flex;
		gap: 10px;
		align-items: center;
		flex-wrap: wrap;
	}
	.dirty {
		font-size: 12px;
		color: var(--warn);
	}
	.danger {
		color: var(--err);
	}

	/* Appearance */
	.choice {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 8px;
	}
	.choice.two {
		grid-template-columns: repeat(2, minmax(0, 1fr));
	}
	.choice button {
		font: inherit;
		color: var(--text);
		background: var(--surface);
		border: 1px solid var(--line-2);
		padding: 10px 12px;
		text-align: left;
		display: flex;
		flex-direction: column;
		gap: 2px;
		cursor: pointer;
	}
	.choice button span {
		font-size: 12px;
		color: var(--text-2);
	}
	.choice button[aria-checked='true'] {
		border-color: var(--accent);
		box-shadow: 0 0 0 1px var(--accent);
		background: var(--accent-soft);
	}

	/* Access, tokens */
	.pw {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 14px;
		align-items: start;
	}
	.pw > div:last-child {
		grid-column: 1 / -1;
	}
	.inline {
		display: flex;
		gap: 10px;
		align-items: flex-end;
	}
	.inline .field {
		flex: 1;
		max-width: 360px;
	}
	.secret {
		background: var(--label);
		color: var(--label-ink);
		border-left: 6px solid var(--ok);
		padding: 12px 14px;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.secret p {
		margin: 0;
		font-size: 14px;
	}
	.secret .row code {
		word-break: break-all;
		flex: 1;
		min-width: 0;
	}
	.secret .btn-secondary {
		color: var(--label-ink);
		border-color: var(--label-line);
	}
	.table-wrap {
		overflow-x: auto;
	}
	table {
		width: 100%;
		border-collapse: collapse;
		font-size: 14px;
	}
	th {
		text-align: left;
		font-family: var(--font-mono);
		font-size: 11px;
		font-weight: 500;
		text-transform: uppercase;
		letter-spacing: 0.08em;
		color: var(--text-2);
		padding: 6px 8px;
		border-bottom: 2px solid var(--line-2);
	}
	td {
		padding: 6px 8px;
		border-bottom: 1px solid var(--line);
		white-space: nowrap;
	}
	td:last-child {
		text-align: right;
	}

	@media (max-width: 760px) {
		.gauge {
			grid-template-columns: repeat(3, minmax(0, 1fr));
		}
		.choice,
		.pw {
			grid-template-columns: minmax(0, 1fr);
		}
		.inline {
			flex-direction: column;
			align-items: stretch;
		}
		.inline .field {
			max-width: none;
		}
		.passwords {
			grid-template-columns: minmax(0, 1fr);
			align-items: stretch;
		}
	}
</style>
