// UI translation, in the 8 languages of the SOKTeam family. English is the reference and the
// fallback; every other dictionary must have exactly the same keys (checked by TypeScript with
// `satisfies`). The logistics metaphor is kept in every language, with the informal address.
//
// Text syntax:
//   {name}                    parameter
//   {n|parcel|parcels}        agreement with the number n: one | other
//   {n|paczka|paczki|paczek}  three forms (Polish, Russian): one | few | many
// The forms follow the plural rules of the language (Intl.PluralRules): French puts 0 in the
// singular, Polish says "2 paczki" but "5 paczek".

import { en } from './en.ts';
import { fr } from './fr.ts';
import { de } from './de.ts';
import { es } from './es.ts';
import { it } from './it.ts';
import { pl } from './pl.ts';
import { pt } from './pt.ts';
import { ru } from './ru.ts';

export type Lang = 'en' | 'fr' | 'de' | 'es' | 'it' | 'pl' | 'pt' | 'ru';
export type Key = keyof typeof en;
type Params = Record<string, string | number>;

const dictionaries: Record<Lang, Record<Key, string>> = { en, fr, de, es, it, pl, pt, ru };
const KEY = 'fret.lang';

/** The languages offered in Settings, each named in itself. Portuguese is the one of Portugal. */
export const languages: { value: Lang; label: string }[] = [
	{ value: 'en', label: 'English' },
	{ value: 'fr', label: 'Français' },
	{ value: 'de', label: 'Deutsch' },
	{ value: 'es', label: 'Español' },
	{ value: 'it', label: 'Italiano' },
	{ value: 'pl', label: 'Polski' },
	{ value: 'pt', label: 'Português' },
	{ value: 'ru', label: 'Русский' }
];

const isLang = (v: string | null | undefined): v is Lang =>
	!!v && languages.some((l) => l.value === v);

/** Locale for Intl (numbers, dates, plurals): 24-hour clock everywhere, Portugal for Portuguese. */
const locales: Record<Lang, string> = {
	en: 'en-GB',
	fr: 'fr-FR',
	de: 'de-DE',
	es: 'es-ES',
	it: 'it-IT',
	pl: 'pl-PL',
	pt: 'pt-PT',
	ru: 'ru-RU'
};

function detect(): Lang {
	try {
		const saved = localStorage.getItem(KEY);
		if (isLang(saved)) return saved;
	} catch {
		// storage unavailable: browser language
	}
	// The first browser language Fret speaks, otherwise English.
	for (const tag of navigator.languages ?? [navigator.language]) {
		const base = tag?.toLowerCase().split('-')[0];
		if (isLang(base)) return base;
	}
	return 'en';
}

class I18n {
	lang = $state<Lang>(detect());

	locale = $derived(locales[this.lang]);

	constructor() {
		document.documentElement.lang = locales[this.lang];
	}

	set(lang: Lang) {
		this.lang = lang;
		document.documentElement.lang = locales[lang];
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

// Plain cache (not reactive state): one Intl.PluralRules per language, built on first use.
const rules: Partial<Record<Lang, Intl.PluralRules>> = {};
function plural(lang: Lang, n: number, forms: string[]): string {
	const cat = (rules[lang] ??= new Intl.PluralRules(locales[lang])).select(n);
	if (forms.length >= 3) return cat === 'one' ? forms[0] : cat === 'few' ? forms[1] : forms[2];
	return cat === 'one' ? forms[0] : forms[1];
}

function format(text: string, params: Params, lang: Lang): string {
	return text.replace(/\{(\w+)((?:\|[^|}]*){2,3})?\}/g, (_, name: string, alts?: string) => {
		const v = params[name];
		if (alts) return plural(lang, Number(v), alts.slice(1).split('|'));
		return v === undefined ? `{${name}}` : String(v);
	});
}

export const i18n = new I18n();

/** Translates a key; reactive: a language change updates the display. */
export function t(key: Key, params?: Params): string {
	return i18n.t(key, params);
}

/** A piece of a translated sentence; `fig` marks a value to show as a figure (mono type). */
export interface Part {
	text: string;
	fig: boolean;
}

/**
 * Translates a key and keeps the values named in `figs` apart, so they can be styled.
 * Those values must be plain parameters (not used for a plural agreement).
 */
export function tParts(key: Key, params: Params, figs: string[]): Part[] {
	const marked: Params = { ...params };
	figs.forEach((name, i) => (marked[name] = `\uE000${i}\uE001`));
	return i18n
		.t(key, marked)
		.split(/(\uE000\d+\uE001)/)
		.filter(Boolean)
		.map((s) => {
			const m = /^\uE000(\d+)\uE001$/.exec(s);
			return m ? { text: String(params[figs[Number(m[1])]]), fig: true } : { text: s, fig: false };
		});
}
