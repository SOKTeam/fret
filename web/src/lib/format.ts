// Display formats by language: decimal sizes ("1,4 Go" / "1.4 GB"), speeds, durations, times.

import { i18n } from './i18n/index.svelte.ts';

/** Shown in place of an unknown or absent value. */
export const NONE = '-';

const units = { fr: ['o', 'Ko', 'Mo', 'Go', 'To'], en: ['B', 'kB', 'MB', 'GB', 'TB'] };

export function bytes(n: number): string {
	if (n < 0 || !Number.isFinite(n)) return NONE;
	const u = units[i18n.lang];
	let v = n;
	let i = 0;
	while (v >= 1000 && i < u.length - 1) {
		v /= 1000;
		i++;
	}
	if (i === 0) return `${n} ${u[0]}`;
	const digits = v < 100 ? 1 : 0;
	return `${v.toLocaleString(i18n.locale, { maximumFractionDigits: digits, minimumFractionDigits: digits })} ${u[i]}`;
}

export function speed(n: number): string {
	return n > 0 ? `${bytes(n)}/s` : NONE;
}

/** Readable remaining time: "45 s", "4 min", "1 h 05". */
export function eta(remaining: number, bps: number): string {
	if (bps <= 0 || remaining <= 0) return NONE;
	const s = Math.round(remaining / bps);
	if (s < 60) return `${s} s`;
	if (s < 3600) return `${Math.round(s / 60)} min`;
	const h = Math.floor(s / 3600);
	const m = Math.round((s % 3600) / 60);
	return `${h} h ${String(m).padStart(2, '0')}`;
}

/** Estimated arrival time: "14:38". */
export function arrival(remaining: number, bps: number): string {
	if (bps <= 0 || remaining <= 0) return NONE;
	return clock(new Date(Date.now() + (remaining / bps) * 1000));
}

export function clock(d: Date | string): string {
	return new Date(d).toLocaleTimeString(i18n.locale, { hour: '2-digit', minute: '2-digit' });
}

export function clockSeconds(d: Date | string): string {
	return new Date(d).toLocaleTimeString(i18n.locale, {
		hour: '2-digit',
		minute: '2-digit',
		second: '2-digit'
	});
}

export function dateTime(d: Date | string): string {
	return new Intl.DateTimeFormat(i18n.locale, { dateStyle: 'short', timeStyle: 'short' }).format(
		new Date(d)
	);
}

export function day(d: Date | string): string {
	return new Date(d).toLocaleDateString(i18n.locale, {
		day: 'numeric',
		month: 'short',
		year: 'numeric'
	});
}

/** Percentage as text: "42%" in English, "42 %" (narrow no-break space) in French. */
export function pct(n: number): string {
	const v = Math.floor(n);
	return i18n.lang === 'fr' ? `${v}\u202f%` : `${v}%`;
}

export function percent(received: number, size: number): number {
	if (size <= 0) return 0;
	return Math.min(100, Math.max(0, (received / size) * 100));
}

/** Unit of the gauge typed in settings: "Mo/s" or "MB/s". */
export function rateUnit(): string {
	return `${units[i18n.lang][2]}/s`;
}

/**
 * Folder shown before a parcel's name: its place in a consignment's tree. A subfolder not opened
 * yet already points inside itself ("a/b" for "b"): the repeated name is left out.
 */
export function parcelDir(file: { subdir: string; name: string }): string {
	const { subdir, name } = file;
	if (!subdir) return '';
	if (subdir === name) return '';
	if (subdir.endsWith('/' + name)) return subdir.slice(0, -name.length - 1);
	return subdir;
}
