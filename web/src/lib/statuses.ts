// Statuts du moteur → lexique Fret. Référence : docs/brand/DIRECTION.md, section « Statuts ».

export type Status =
	| 'queued'
	| 'resolving'
	| 'waiting'
	| 'downloading'
	| 'retrying'
	| 'paused'
	| 'verifying'
	| 'extracting'
	| 'finished'
	| 'offline'
	| 'corrupted'
	| 'duplicate';

/** Couleur du tampon : béton, signalisation, douane (bleu), avis (orange), livré (vert), retour (rouge). */
export type Tone = 'quai' | 'transit' | 'customs' | 'notice' | 'ok' | 'ko';

interface StatusInfo {
	label: string; // libellé courant
	stamp: string; // texte du tampon
	tone: Tone;
}

export const statuses: Record<Status, StatusInfo> = {
	queued: { label: 'À quai', stamp: 'À quai', tone: 'quai' },
	// « Chez le transitaire » quand un transitaire intervient (jalon 3) ; sinon simple prise en charge.
	resolving: { label: 'Pris en charge', stamp: 'Pris en charge', tone: 'transit' },
	waiting: { label: 'Retenu en douane', stamp: 'En douane', tone: 'customs' },
	downloading: { label: 'En transit', stamp: 'En transit', tone: 'transit' },
	retrying: { label: 'Avis de passage', stamp: 'Avis de passage', tone: 'notice' },
	paused: { label: 'Bloqué au quai', stamp: 'Bloqué', tone: 'quai' },
	verifying: { label: 'Contrôle à réception', stamp: 'Contrôle', tone: 'transit' },
	extracting: { label: 'Déballage', stamp: 'Déballage', tone: 'transit' },
	finished: { label: 'Livré', stamp: 'Livré', tone: 'ok' },
	offline: { label: 'Retour expéditeur', stamp: 'Retour expéditeur', tone: 'ko' },
	corrupted: { label: 'Colis endommagé', stamp: 'Endommagé', tone: 'ko' },
	duplicate: { label: 'Déjà en entrepôt', stamp: 'Déjà reçu', tone: 'quai' }
};

/** Colonnes de l'écran « Le quai ». */
export type Stage = 'dock' | 'transit' | 'delivered' | 'unpacked' | 'returns';

export const stages: { id: Stage; label: string }[] = [
	{ id: 'dock', label: 'À quai' },
	{ id: 'transit', label: 'En transit' },
	{ id: 'delivered', label: 'Livré' },
	{ id: 'unpacked', label: 'Déballé' },
	{ id: 'returns', label: 'Retours' }
];

export function stageOf(f: { status: Status; unpacked?: boolean }): Stage {
	if (f.status === 'finished' && f.unpacked) return 'unpacked';
	switch (f.status) {
		case 'resolving':
		case 'waiting':
		case 'downloading':
		case 'verifying':
		case 'extracting':
			return 'transit';
		case 'finished':
			return 'delivered';
		case 'offline':
		case 'corrupted':
		case 'duplicate':
			return 'returns';
		default:
			return 'dock';
	}
}

/** Le colis occupe-t-il une porte de quai ? */
export function isActive(s: Status): boolean {
	return s === 'resolving' || s === 'waiting' || s === 'downloading' || s === 'verifying';
}

export const canPause = (s: Status) =>
	s === 'queued' || s === 'retrying' || s === 'waiting' || isActive(s);
export const canResume = (s: Status) =>
	s === 'paused' ||
	s === 'retrying' ||
	s === 'waiting' ||
	s === 'offline' ||
	s === 'corrupted' ||
	s === 'duplicate';

export type Priority = 'express' | 'standard' | 'night';

export const priorities: { value: Priority; label: string; hint: string }[] = [
	{ value: 'standard', label: 'Standard', hint: 'à la suite du quai' },
	{ value: 'express', label: 'Express', hint: 'prochaine porte libre' },
	{ value: 'night', label: 'De nuit', hint: 'après tous les autres envois' }
];
