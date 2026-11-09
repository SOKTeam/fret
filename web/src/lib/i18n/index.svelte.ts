// UI translation. English is the reference and the fallback; French must have exactly the same keys
// (checked by TypeScript in fr.ts). The logistics metaphor is kept in both languages.
//
// Text syntax:
//   {name}             parameter
//   {n|parcel|parcels} agreement with the number n (singular | plural)

import { en } from './en.ts';
import { fr } from './fr.ts';

export type Lang = 'en' | 'fr';
export type Key = keyof typeof en;
type Params = Record<string, string | number>;

const dictionaries: Record<Lang, Record<Key, string>> = { en, fr };
const KEY = 'fret.lang';

function detect(): Lang {
	try {
		const saved = localStorage.getItem(KEY);
		if (saved === 'fr' || saved === 'en') return saved;
	} catch {
		// storage unavailable: browser language
	}
	return navigator.language?.toLowerCase().startsWith('fr') ? 'fr' : 'en';
}

class I18n {
	lang = $state<Lang>(detect());

	/** Locale for Intl (numbers, dates): 24-hour clock in both languages. */
	locale = $derived(this.lang === 'fr' ? 'fr-FR' : 'en-GB');

	constructor() {
		document.documentElement.lang = this.lang;
	}

	set(lang: Lang) {
		this.lang = lang;
		document.documentElement.lang = lang;
		try {
			localStorage.setItem(KEY, lang);
		} catch {
			// preference not remembered
		}
	}

	has(key: string): key is Key {
		return key in en;
	}

	t(key: Key, params: Params = {}): string {
		const text = dictionaries[this.lang][key] ?? en[key] ?? key;
		return format(text, params, this.lang);
	}
}

function format(text: string, params: Params, lang: Lang): string {
	return text.replace(
		/\{(\w+)(?:\|([^|}]*)\|([^}]*))?\}/g,
		(_, name: string, one?: string, many?: string) => {
			const v = params[name];
			if (one !== undefined && many !== undefined) {
				const n = Number(v);
				// French: 0 and 1 are singular; English: 1 only.
				const singular = lang === 'fr' ? Math.abs(n) < 2 : n === 1;
				return singular ? one : many;
			}
			return v === undefined ? `{${name}}` : String(v);
		}
	);
}

export const i18n = new I18n();

/** Translates a key; reactive: a language change updates the display. */
export function t(key: Key, params?: Params): string {
	return i18n.t(key, params);
}
