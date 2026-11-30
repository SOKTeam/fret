<script lang="ts">
	import type { ScheduleWindow } from '#lib/api.ts';
	import { t, type Key } from '#lib/i18n/index.svelte.ts';

	// Week of the dock hours (identity: "Dock hours" timeline): one 24 h track per day, the slots
	// drawn on it. A slot that ends before it starts runs past midnight into the next day.
	let { schedule, gaugeLabel }: { schedule: ScheduleWindow[]; gaugeLabel: string } = $props();

	type Action = ScheduleWindow['action'];
	type Seg = { from: number; to: number; action: Action }; // minutes
	const order: Action[] = ['limit', 'night', 'close']; // the strictest is drawn on top

	const minutes = (hhmm: string) => {
		const [h, m] = hhmm.split(':').map(Number);
		return Number.isFinite(h) && Number.isFinite(m) ? Math.min(1440, h * 60 + m) : NaN;
	};

	const week = $derived.by(() => {
		const out: Seg[][] = Array.from({ length: 7 }, () => []);
		for (const w of schedule) {
			const s = minutes(w.start);
			const e = minutes(w.end);
			if (Number.isNaN(s) || Number.isNaN(e)) continue;
			for (const d of w.days) {
				const i = d - 1;
				if (i < 0 || i > 6) continue;
				if (e > s) {
					out[i].push({ from: s, to: e, action: w.action });
				} else {
					out[i].push({ from: s, to: 1440, action: w.action });
					if (e > 0) out[(i + 1) % 7].push({ from: 0, to: e, action: w.action });
				}
			}
		}
		for (const day of out) day.sort((a, b) => order.indexOf(a.action) - order.indexOf(b.action));
		return out;
	});

	const dayName = (d: number) => t(`day.long.${d}` as Key);
	const pct = (m: number) => `${((m / 1440) * 100).toFixed(3)}%`;
	const hh = (m: number) =>
		`${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`;
	const actionLabel = (a: Action) => t(`settings.action.${a}` as Key);
</script>

<div class="hours">
	<div class="ax" aria-hidden="true">
		<span></span>
		<div>
			{#each [0, 4, 8, 12, 16, 20] as h (h)}
				<span style:left={pct(h * 60)}
					>{t('settings.storeHours', { n: String(h).padStart(2, '0') })}</span
				>
			{/each}
		</div>
	</div>
	{#each week as segs, i (i)}
		<div class="day">
			<span class="dn" title={dayName(i + 1)}>{t(`day.abbr.${i + 1}` as Key)}</span>
			<div class="tr" role="img" aria-label={dayName(i + 1)}>
				{#each segs as s, j (j)}
					<i
						class={s.action}
						style:left={pct(s.from)}
						style:width={pct(s.to - s.from)}
						title="{actionLabel(s.action)} · {hh(s.from)}–{hh(s.to)}"
					></i>
				{/each}
			</div>
		</div>
	{/each}
	<div class="leg">
		<span><i class="open"></i>{t('settings.legend.open', { value: gaugeLabel })}</span>
		<span><i class="night"></i>{t('settings.legend.night')}</span>
		<span><i class="limit"></i>{t('settings.legend.limit')}</span>
		<span><i class="close"></i>{t('settings.legend.close')}</span>
	</div>
</div>

<style>
	.hours {
		display: flex;
		flex-direction: column;
		gap: 7px;
	}
	.ax,
	.day {
		display: grid;
		grid-template-columns: 36px minmax(0, 1fr);
		align-items: center;
		gap: 10px;
	}
	.ax {
		font-family: var(--font-mono);
		font-size: 10px;
		color: var(--text-3);
	}
	.ax div {
		position: relative;
		height: 14px;
	}
	.ax div span {
		position: absolute;
		top: 0;
		white-space: nowrap;
	}
	.dn {
		font-size: 11px;
		font-weight: 600;
		letter-spacing: 0.08em;
		color: var(--text-3);
		text-transform: uppercase;
	}
	/* One day: open hours in a quiet grey, the slots drawn on it. */
	.tr {
		height: 10px;
		position: relative;
		border-radius: 3px;
		background: var(--line-2);
		overflow: hidden;
	}
	.tr i {
		position: absolute;
		top: 0;
		bottom: 0;
		display: block;
	}
	.night {
		background: var(--accent);
	}
	.limit {
		background: repeating-linear-gradient(-45deg, var(--accent) 0 3px, transparent 3px 6px);
	}
	.close {
		background: var(--bg);
		box-shadow: inset 0 0 0 1px var(--line-2);
	}
	.open {
		background: var(--line-2);
	}
	.leg {
		display: flex;
		flex-wrap: wrap;
		gap: 6px 16px;
		margin-top: 10px;
		font-size: 12px;
		line-height: 16px;
		color: var(--text-2);
	}
	.leg i {
		display: inline-block;
		width: 14px;
		height: 8px;
		margin-right: 6px;
		border-radius: 2px;
		vertical-align: 0;
	}
</style>
