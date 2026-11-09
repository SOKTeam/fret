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
				<span style:left={pct(h * 60)}>{String(h).padStart(2, '0')} h</span>
			{/each}
		</div>
	</div>
	{#each week as segs, i (i)}
		<div class="day">
			<span class="dn" title={dayName(i + 1)}>{dayName(i + 1).slice(0, 3)}</span>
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
		background: var(--surface);
		border: 1px solid var(--line);
		padding: 16px;
		display: flex;
		flex-direction: column;
		gap: 6px;
	}
	.ax,
	.day {
		display: grid;
		grid-template-columns: 40px minmax(0, 1fr);
		align-items: center;
		gap: 8px;
	}
	.ax {
		font-family: var(--font-mono);
		font-size: 11px;
		color: var(--text-2);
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
		font-family: var(--font-mono);
		font-size: 11px;
		color: var(--text-2);
		text-transform: uppercase;
	}
	.tr {
		height: 22px;
		position: relative;
		background: var(--accent-soft);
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
		background: repeating-linear-gradient(-45deg, var(--accent) 0 6px, transparent 6px 12px);
	}
	.close {
		background: var(--surface-3);
		box-shadow: inset 0 0 0 1px var(--line-2);
	}
	.open {
		background: var(--accent-soft);
	}
	.leg {
		display: flex;
		gap: 18px;
		font-size: 13px;
		color: var(--text-2);
		flex-wrap: wrap;
		margin-top: 6px;
	}
	.leg i {
		display: inline-block;
		width: 14px;
		height: 10px;
		margin-right: 6px;
		vertical-align: -1px;
	}
	.leg .limit {
		background: repeating-linear-gradient(-45deg, var(--accent) 0 3px, transparent 3px 6px);
	}
</style>
