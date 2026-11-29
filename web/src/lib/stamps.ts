// Stamps of the tracking stub: the steps a parcel went through, oldest first.

import type { EventView, FileView } from './api.ts';
import type { StampMark } from './components/ShippingLabel.svelte';
import { clock } from './format.ts';
import { t } from './i18n/index.svelte.ts';
import { statusStamp, toneOf } from './statuses.ts';

const doorName = (door: number) => t('scene.door', { n: String(door).padStart(2, '0') });

function currentLabel(f: FileView): Pick<StampMark, 'label' | 'tone'> {
	return f.status === 'finished' && f.unpacked
		? { label: t('stamp.unpacked'), tone: 'ok' }
		: { label: statusStamp(f.status), tone: toneOf(f.status) };
}

/**
 * Without the history (the dock list): registered, then the current step. A parcel at a door
 * gets its door rather than a time, as its update time moves with the progress.
 */
export function stampsOf(f: FileView, door: number | null): StampMark[] {
	const registered: StampMark = {
		label: t('stamp.registered'),
		sub: clock(f.createdAt),
		tone: 'dock'
	};
	if (f.status === 'queued') return [{ ...registered, label: statusStamp(f.status) }];
	return [registered, { ...currentLabel(f), sub: door ? doorName(door) : clock(f.updatedAt) }];
}

/** From the tracking history: one stamp per change of step, with the time it happened. */
export function stampsFromHistory(
	f: FileView,
	history: EventView[],
	door: number | null
): StampMark[] {
	const out: StampMark[] = [];
	for (const ev of history) {
		const mark: StampMark =
			ev.code === 'registered'
				? { label: t('stamp.registered'), sub: clock(ev.at), tone: 'dock' }
				: { label: statusStamp(ev.status), sub: clock(ev.at), tone: toneOf(ev.status) };
		if (out.at(-1)?.label === mark.label) out[out.length - 1] = mark;
		else out.push(mark);
	}
	if (f.status === 'finished' && f.unpacked && out.at(-1)?.label !== t('stamp.unpacked'))
		out.push({ label: t('stamp.unpacked'), sub: clock(f.updatedAt), tone: 'ok' });
	if (!out.length) return stampsOf(f, door);
	const last = out[out.length - 1];
	if (door) last.sub = `${last.sub} · ${doorName(door)}`;
	return out;
}
