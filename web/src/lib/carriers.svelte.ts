// Display names of the carriers ("googledrive" → "Google Drive"), loaded once from the server.
// A parcel's hoster is a plugin identifier, or a domain for direct links (shown as is).
import { api, type CarriersResponse } from '#lib/api.ts';

let titles = $state<Record<string, string>>({});
let hosters = $state<{ name: string; title: string }[]>([]);
let loading: Promise<void> | null = null;

/** Loads the names (once; on failure the identifiers are shown). */
export function loadCarrierTitles(): Promise<void> {
	loading ??= api
		.get<CarriersResponse>('/carriers')
		.then((r) => {
			const out: Record<string, string> = {};
			for (const c of [...r.hosters, ...r.debrids]) out[c.name] = c.title;
			titles = out;
			hosters = r.hosters.map((h) => ({ name: h.name, title: h.title }));
		})
		.catch(() => {
			loading = null;
		});
	return loading;
}

/** Display name of a carrier or forwarder. */
export function carrierTitle(name: string): string {
	return titles[name] ?? name;
}

/** The carriers (hosters), in registration order. */
export function carrierList(): { name: string; title: string }[] {
	return hosters;
}
