// Ink colours on label paper (stamps), readable in both themes.

import type { Tone } from './statuses.ts';

const inks: Record<Tone, string> = {
	dock: '#3a3a36',
	transit: 'var(--stamp)',
	customs: '#2b5bb8',
	notice: '#a3470f',
	ok: '#1f7a45',
	ko: '#c0341f'
};

export const inkOf = (tone: Tone) => inks[tone];
