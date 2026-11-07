// Thème de l'interface : quai de nuit, quai de jour, ou selon le système.
// Le choix est une préférence locale au navigateur ; app.html l'applique avant le premier rendu.

export type ThemeChoice = 'auto' | 'dark' | 'light';

const KEY = 'fret.theme';
const media = () => window.matchMedia('(prefers-color-scheme: light)');

function read(): ThemeChoice {
	try {
		const v = localStorage.getItem(KEY);
		if (v === 'dark' || v === 'light') return v;
	} catch {
		// stockage indisponible (navigation privée…) : thème du système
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
			// préférence non mémorisée, mais appliquée
		}
		apply(choice);
	}
}

export const theme = new Theme();
