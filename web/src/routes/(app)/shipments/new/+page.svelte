<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { api, ApiError, type CheckResult, type PackageView } from '#lib/api.ts';
	import { bytes, NONE } from '#lib/format.ts';
	import { priorityHint, priorityIds, priorityLabel, type Priority } from '#lib/statuses.ts';
	import { errorMessage } from '#lib/errors.ts';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { carrierTitle } from '#lib/carriers.svelte.ts';
	import ScreenTitle from '#lib/components/ScreenTitle.svelte';

	let text = $state('');
	let name = $state('');
	let dir = $state('');
	let priority = $state<Priority>('standard');
	let password = $state('');
	let busy = $state(false);
	let error = $state('');

	interface Parsed {
		url: string;
		name: string;
		host: string;
	}

	// Same rule as the server (queue.ParseLinks): http(s) links, no duplicates, the rest is ignored.
	const parsed = $derived.by(() => {
		const links: Parsed[] = [];
		// Variables local to the computation: no reactivity needed.
		// eslint-disable-next-line svelte/prefer-svelte-reactivity
		const seen = new Set<string>();
		let ignored = 0;
		for (const tok of text.split(/\s+/).filter(Boolean)) {
			let u: URL;
			try {
				// eslint-disable-next-line svelte/prefer-svelte-reactivity
				u = new URL(tok);
			} catch {
				ignored++;
				continue;
			}
			if ((u.protocol !== 'http:' && u.protocol !== 'https:') || !u.hostname) {
				ignored++;
				continue;
			}
			// The #fragment is kept, as on the server: some carriers put the decryption key there (MEGA).
			if (seen.has(u.href)) continue;
			seen.add(u.href);
			const last = decodeURIComponent(u.pathname.split('/').filter(Boolean).pop() ?? '');
			links.push({
				url: u.href,
				name: last || t('shipment.nameAtDeparture'),
				host: u.hostname.replace(/^www\./, '')
			});
		}
		return { links, ignored };
	});

	// Links are checked with the carriers 0.7 s after the last keystroke.

	let checks = $state(new Map<string, CheckResult>());
	let checking = $state(false);
	let checkTimer: ReturnType<typeof setTimeout> | undefined;
	let checkSeq = 0;
	$effect(() => {
		const urls = parsed.links.map((l) => l.url).filter((u) => !checks.has(u));
		clearTimeout(checkTimer);
		if (!urls.length) return;
		checkTimer = setTimeout(async () => {
			const seq = ++checkSeq;
			checking = true;
			try {
				const res = await api.post<{ results: CheckResult[] }>('/links/check', {
					links: urls.slice(0, 100)
				});
				// eslint-disable-next-line svelte/prefer-svelte-reactivity
				const next = new Map(checks);
				for (const r of res.results) next.set(r.url, r);
				checks = next;
			} catch {
				// indicative check: shipping is still possible
			} finally {
				if (seq === checkSeq) checking = false;
			}
		}, 700);
		return () => clearTimeout(checkTimer);
	});

	const offline = $derived(parsed.links.filter((l) => checks.get(l.url)?.online === 'offline'));
	const sendable = $derived(parsed.links.filter((l) => checks.get(l.url)?.online !== 'offline'));
	const totalSize = $derived(
		sendable.reduce((n, l) => {
			const s = checks.get(l.url)?.size ?? -1;
			return s > 0 ? n + s : n;
		}, 0)
	);
	const count = $derived(sendable.length);
	const hosts = $derived([
		...new Set(parsed.links.map((l) => carrierTitle(checks.get(l.url)?.hoster || l.host)))
	]);
	const defaultName = $derived(
		count === 1
			? parsed.links[0].name
			: count > 1
				? t('shipment.defaultName', { n: count })
				: t('shipment.new')
	);

	async function ship(e: SubmitEvent) {
		e.preventDefault();
		if (!count) return;
		busy = true;
		error = '';
		try {
			await api.post<PackageView>('/packages', {
				name,
				dir,
				priority,
				password,
				links: sendable.map((l) => l.url)
			});
			await goto(resolve('/(app)'));
		} catch (err) {
			error = err instanceof ApiError ? errorMessage(err) : t('shipment.failed');
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>{t('shipment.new')} · Fret</title></svelte:head>

<div>
	<a class="crumb mono" href={resolve('/(app)')}>← {t('nav.dock')}</a>
	<ScreenTitle title={t('shipment.new')} subtitle={t('shipment.subtitle')} />
</div>

<form class="ship" onsubmit={ship}>
	<div class="col">
		<section class="step">
			<h2 class="stencil"><span>1</span>{t('shipment.step1')}</h2>
			<label class="sr-only" for="links">{t('shipment.linksLabel')}</label>
			<!-- svelte-ignore a11y_autofocus -->
			<textarea
				id="links"
				class="input"
				bind:value={text}
				autofocus
				spellcheck="false"
				placeholder="https://example.com/file.zip&#10;https://example.com/other-file.iso"
			></textarea>
			<p class="hint mono">
				{t('shipment.detected', { n: count })}{parsed.ignored
					? ` · ${t('shipment.ignored', { n: parsed.ignored })}`
					: ''}{checking ? ` · ${t('common.checking')}` : ''}
			</p>
			{#if count}
				<div class="parsed-wrap">
					<div class="parsed">
						<div class="h">
							<span>{t('shipment.col.parcel')}</span><span>{t('label.carrier')}</span><span
								>{t('label.weight')}</span
							><span>{t('shipment.col.availability')}</span>
						</div>
						{#each parsed.links as l (l.url)}
							{@const c = checks.get(l.url)}
							<div>
								<span class="fn" title={c?.note || l.url}>{c?.name || l.name}</span>
								<span>{carrierTitle(c?.hoster || l.host)}</span>
								<span class="mono">{c && c.size > 0 ? bytes(c.size) : NONE}</span>
								{#if !c}
									<span class="mono muted">…</span>
								{:else if c.online === 'online'}
									<span class="ok">● {t('shipment.online')}</span>
								{:else if c.online === 'offline'}
									<span class="ko">● {t('shipment.offline')}</span>
								{:else}
									<span class="muted" title={c.note}>○ {t('shipment.unknown')}</span>
								{/if}
							</div>
						{/each}
					</div>
				</div>
			{/if}
		</section>

		<section class="step">
			<h2 class="stencil"><span>2</span>{t('shipment.step2')}</h2>
			<div class="opts">
				<div class="field">
					<label for="name">{t('shipment.name')}</label>
					<input
						id="name"
						class="input"
						bind:value={name}
						maxlength="120"
						placeholder={defaultName}
					/>
				</div>
				<div class="field">
					<label for="password">{t('common.password')}</label>
					<input
						id="password"
						class="input"
						type="password"
						autocomplete="off"
						bind:value={password}
						placeholder={t('common.none')}
						aria-describedby="password-hint"
					/>
					<span class="hint" id="password-hint">{t('shipment.passwordHint')}</span>
				</div>
				<div class="field">
					<label for="dir">{t('label.warehouse')}</label>
					<div class="dir">
						<span class="mono">{t('shipment.warehousePrefix')}</span>
						<input
							id="dir"
							class="input"
							bind:value={dir}
							placeholder={t('shipment.dirPlaceholder')}
							aria-describedby="dir-hint"
						/>
					</div>
					<span class="hint" id="dir-hint">{t('shipment.dirHint')}</span>
				</div>
			</div>
		</section>

		<section class="step">
			<h2 class="stencil"><span>3</span>{t('label.priority')}</h2>
			<div class="choice" role="radiogroup" aria-label={t('label.priority')}>
				{#each priorityIds as p (p)}
					<button
						type="button"
						role="radio"
						aria-checked={priority === p}
						onclick={() => (priority = p)}
					>
						<b>{priorityLabel(p)}</b><span>{priorityHint(p)}</span>
					</button>
				{/each}
			</div>
		</section>
	</div>

	<aside class="preview">
		<span class="caps">{t('shipment.preview')}</span>
		<div class="lbl">
			<div class="r1">
				<b>{t('shipment.previewHead')}</b><span>{t('dock.parcels', { n: count })}</span>
			</div>
			<div class="fn">{name || defaultName}</div>
			<span class="stamp">{count ? t('shipment.ready') : t('shipment.empty')}</span>
			<div class="grid">
				<div>
					<small>{t('label.carrier')}</small>{hosts.length
						? hosts.slice(0, 2).join(', ') + (hosts.length > 2 ? '…' : '')
						: NONE}
				</div>
				<div><small>{t('label.priority')}</small>{priorityLabel(priority)}</div>
				<div>
					<small>{t('label.totalWeight')}</small>{totalSize > 0 ? bytes(totalSize) : NONE}
				</div>
				<div>
					<small>{t('common.password')}</small>{password ? t('common.yes') : t('common.none')}
				</div>
				<div class="wide">
					<small>{t('label.warehouse')}</small>{t('shipment.warehousePrefix')}{dir.trim()}
				</div>
			</div>
			<div class="track">
				<span><i></i>{t('track.taken')}</span><span><i></i>{t('track.transit')}</span><span
					><i></i>{t('track.delivered')}</span
				><span><i></i>{t('track.unpacked')}</span>
			</div>
		</div>
		{#if error}<p class="alert" role="alert">{error}</p>{/if}
		<button class="btn btn-primary btn-big" type="submit" disabled={!count || busy}>
			{busy
				? t('shipment.shipping')
				: count
					? t('shipment.shipN', { n: count })
					: t('shipment.ship')}
		</button>
		{#if offline.length}
			<span class="mono note">{t('shipment.dropped', { n: offline.length })}</span>
		{/if}
	</aside>
</form>

<style>
	.crumb {
		color: var(--text-2);
		text-decoration: none;
	}
	.crumb:hover {
		color: var(--text);
	}
	.ship {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 320px;
		gap: 24px;
	}
	.col {
		display: flex;
		flex-direction: column;
		gap: 22px;
		min-width: 0;
	}
	.step h2 {
		margin: 0 0 10px;
		font-size: 26px;
		display: flex;
		gap: 10px;
		align-items: baseline;
	}
	.step h2 span {
		color: var(--accent-text);
	}
	textarea.input {
		min-height: 140px;
		font-family: var(--font-mono);
		font-size: 13px;
		line-height: 1.6;
		resize: vertical;
	}
	.hint {
		margin: 6px 0 0;
		color: var(--text-2);
		font-size: 12px;
	}
	.parsed-wrap {
		margin-top: 10px;
		overflow-x: auto;
	}
	.parsed {
		border: 1px solid var(--line);
		background: var(--surface);
		max-height: 260px;
		overflow-y: auto;
	}
	.parsed div {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 120px 80px 120px;
		min-width: 520px;
		gap: 10px;
		padding: 8px 12px;
		border-bottom: 1px solid var(--line);
		font-size: 13px;
		align-items: center;
	}
	.parsed div:last-child {
		border-bottom: 0;
	}
	.parsed .h {
		font-family: var(--font-mono);
		font-size: 10px;
		text-transform: uppercase;
		letter-spacing: 0.08em;
		color: var(--text-2);
		position: sticky;
		top: 0;
		background: var(--surface);
	}
	.parsed .fn {
		font-family: var(--font-mono);
		font-size: 12px;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.ok {
		color: var(--ok);
		font-weight: 600;
	}
	.ko {
		color: var(--err);
		font-weight: 600;
	}
	.muted {
		color: var(--text-3);
	}
	.note {
		color: var(--text-2);
		text-align: center;
	}
	.opts {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 14px;
	}
	.dir {
		display: flex;
		align-items: center;
		gap: 6px;
	}
	.dir .mono {
		color: var(--text-2);
	}
	.choice {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 10px;
	}
	.choice button {
		font: inherit;
		color: var(--text);
		border: 1px solid var(--line-2);
		border-radius: var(--r);
		padding: 12px;
		background: var(--surface);
		display: flex;
		flex-direction: column;
		gap: 2px;
		text-align: left;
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
	.preview {
		display: flex;
		flex-direction: column;
		gap: 12px;
		position: sticky;
		top: 76px;
		align-self: start;
	}
	.lbl {
		background: var(--label);
		color: var(--label-ink);
		border: 1px solid var(--label-line);
		border-radius: var(--r);
		display: flex;
		flex-direction: column;
		position: relative;
		overflow: hidden;
		box-shadow: var(--shadow);
	}
	.r1 {
		display: flex;
		justify-content: space-between;
		align-items: center;
		padding: 7px 12px;
		border-bottom: 2px solid var(--label-ink);
		font-family: var(--font-mono);
		font-size: 12px;
	}
	.r1 b {
		letter-spacing: 0.04em;
	}
	.lbl .fn {
		padding: 10px 12px 18px;
		font-weight: 700;
		font-size: 17px;
		line-height: 1.15;
		word-break: break-word;
		padding-right: 90px;
	}
	.lbl .stamp {
		position: absolute;
		right: 10px;
		top: 44px;
		background: rgb(244 243 236 / 0.9);
		font-size: 19px;
		transform: rotate(-8deg);
		color: #5d5c57;
	}
	.grid {
		display: grid;
		grid-template-columns: 1fr 1fr;
		border-top: 1px solid var(--label-ink);
	}
	.grid div {
		padding: 6px 12px;
		border-bottom: 1px solid var(--label-line);
		font-size: 13px;
		font-weight: 600;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.grid div:nth-child(odd):not(.wide) {
		border-right: 1px solid var(--label-line);
	}
	.grid .wide {
		grid-column: 1 / -1;
		font-family: var(--font-mono);
		font-size: 12px;
	}
	.grid small {
		display: block;
		font-family: var(--font-mono);
		font-size: 10px;
		font-weight: 500;
		letter-spacing: 0.08em;
		text-transform: uppercase;
		color: var(--label-2);
	}
	.track {
		display: grid;
		grid-template-columns: repeat(4, 1fr);
		gap: 4px;
		padding: 10px 12px 12px;
	}
	.track span {
		display: flex;
		flex-direction: column;
		gap: 4px;
		font-family: var(--font-mono);
		font-size: 9.5px;
		text-transform: uppercase;
		color: #8a8982;
	}
	.track i {
		height: 6px;
		background: #dddbd2;
		display: block;
	}
	@media (max-width: 900px) {
		.ship {
			grid-template-columns: minmax(0, 1fr);
		}
		.preview {
			position: static;
		}
	}
	@media (max-width: 620px) {
		.opts,
		.choice {
			grid-template-columns: minmax(0, 1fr);
		}
	}
</style>
