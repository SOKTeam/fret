// UI theme: night dock, day dock, or following the system.
// The choice is a per-browser preference; app.html applies it before the first render.

export type ThemeChoice = 'auto' | 'dark' | 'light';

const KEY = 'fret.theme';
const media = () => window.matchMedia('(prefers-color-scheme: light)');

function read(): ThemeChoice {
	try {
		const v = localStorage.getItem(KEY);
		if (v === 'dark' || v === 'light') return v;
	} catch {
		// storage unavailable (private browsing…): system theme
	}
	return 'auto';
}

function apply(choice: ThemeChoice) {
	const resolved = choice === 'auto' ? (media().matches ? 'light' : 'dark') : choice;
	document.documentElement.dataset.theme = resolved;
}

class Theme {
	choice = $state<ThemeChoice>(read());

	constructor() {
		media().addEventListener('change', () => {
			if (this.choice === 'auto') apply('auto');
		});
	}

	set(choice: ThemeChoice) {
		this.choice = choice;
		try {
			if (choice === 'auto') localStorage.removeItem(KEY);
			else localStorage.setItem(KEY, choice);
		} catch {
			// preference not remembered, but applied
		}
		apply(choice);
	}
}

export const theme = new Theme();
