// Formats d'affichage français : tailles décimales (« 1,4 Go »), débits, durées, heures.

const units = ['o', 'Ko', 'Mo', 'Go', 'To'];

export function bytes(n: number): string {
	if (n < 0 || !Number.isFinite(n)) return '-';
	let v = n;
	let i = 0;
	while (v >= 1000 && i < units.length - 1) {
		v /= 1000;
		i++;
	}
	if (i === 0) return `${n} o`;
	const digits = v < 10 ? 1 : v < 100 ? 1 : 0;
	return `${v.toLocaleString('fr-FR', { maximumFractionDigits: digits, minimumFractionDigits: digits })} ${units[i]}`;
}

export function speed(n: number): string {
	return n > 0 ? `${bytes(n)}/s` : '-';
}

/** Temps restant lisible : « 45 s », « 4 min », « 1 h 05 ». */
export function eta(remaining: number, bps: number): string {
	if (bps <= 0 || remaining <= 0) return '-';
	const s = Math.round(remaining / bps);
	if (s < 60) return `${s} s`;
	if (s < 3600) return `${Math.round(s / 60)} min`;
	const h = Math.floor(s / 3600);
	const m = Math.round((s % 3600) / 60);
	return `${h} h ${String(m).padStart(2, '0')}`;
}

/** Heure d'arrivée estimée : « 14:38 ». */
export function arrival(remaining: number, bps: number): string {
	if (bps <= 0 || remaining <= 0) return '-';
	return clock(new Date(Date.now() + (remaining / bps) * 1000));
}

export function clock(d: Date | string): string {
	return new Date(d).toLocaleTimeString('fr-FR', { hour: '2-digit', minute: '2-digit' });
}

export function clockSeconds(d: Date | string): string {
	return new Date(d).toLocaleTimeString('fr-FR', {
		hour: '2-digit',
		minute: '2-digit',
		second: '2-digit'
	});
}

export function dateTime(d: Date | string): string {
	return new Intl.DateTimeFormat('fr-FR', { dateStyle: 'short', timeStyle: 'short' }).format(
		new Date(d)
	);
}

export function percent(received: number, size: number): number {
	if (size <= 0) return 0;
	return Math.min(100, Math.max(0, (received / size) * 100));
}
