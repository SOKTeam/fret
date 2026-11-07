import type { Priority, Status } from './statuses.ts';

// Client de l'API Fret (/api/v1). Toutes les erreurs arrivent sous la forme {"error": {code, message}}.

export class ApiError extends Error {
	constructor(
		readonly status: number,
		readonly code: string,
		message: string
	) {
		super(message);
		this.name = 'ApiError';
	}
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
	let res: Response;
	try {
		res = await fetch(`/api/v1${path}`, {
			method,
			credentials: 'same-origin',
			headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
			body: body === undefined ? undefined : JSON.stringify(body)
		});
	} catch {
		throw new ApiError(0, 'network', 'Fret ne répond pas. Le serveur est-il démarré ?');
	}

	if (res.status === 204) return undefined as T;

	const data = await res.json().catch(() => null);
	if (!res.ok) {
		const err = data?.error;
		throw new ApiError(res.status, err?.code ?? 'unknown', err?.message ?? `Erreur ${res.status}`);
	}
	return data as T;
}

export const api = {
	get: <T>(path: string) => request<T>('GET', path),
	post: <T>(path: string, body?: unknown) => request<T>('POST', path, body ?? {}),
	put: <T>(path: string, body: unknown) => request<T>('PUT', path, body),
	patch: <T>(path: string, body: unknown) => request<T>('PATCH', path, body),
	delete: <T = void>(path: string) => request<T>('DELETE', path)
};

// ---------- Types de l'API ----------

export type AuthMode = 'password' | 'none';

export interface AuthState {
	mode: AuthMode;
	setupRequired: boolean;
	authenticated: boolean;
}

export interface Health {
	status: string;
	version: string;
}

export interface ApiToken {
	id: number;
	name: string;
	prefix: string;
	createdAt: string;
	lastUsedAt: string | null;
}

export interface CreatedToken {
	token: ApiToken;
	secret: string;
}

// ---------- Quai ----------

export interface QueueSettings {
	open: boolean;
	slots: number;
	speedLimit: number; // octets/s, 0 = illimité
	segments: number;
}

export interface QueueState {
	settings: QueueSettings;
	active: number;
	speed: number;
}

export interface FileView {
	id: number;
	number: string;
	packageId: number;
	url: string;
	name: string;
	size: number;
	received: number;
	speed: number;
	hoster: string;
	debrid: string;
	status: Status;
	error: string;
	attempts: number;
	waitUntil: string | null;
	unpacked: boolean;
	unpackError: string;
	createdAt: string;
	updatedAt: string;
}

export interface PackageView {
	id: number;
	name: string;
	dir: string;
	priority: Priority;
	position: number;
	held: boolean;
	source: string;
	createdAt: string;
	files: FileView[];
}

export interface Snapshot {
	state: QueueState;
	packages: PackageView[];
}

export interface SegmentView {
	index: number;
	start: number;
	end: number;
	received: number;
}

export interface EventView {
	status: Status;
	message: string;
	at: string;
}

export interface FileDetail {
	file: FileView;
	package: PackageView;
	segments: SegmentView[];
	history: EventView[];
}

export interface ProgressEvent {
	files: { id: number; received: number; size: number; speed: number }[];
	speed: number;
}

// ---------- Transporteurs et transitaires ----------

export type AccountStatus = 'unknown' | 'ok' | 'free' | 'expired' | 'invalid' | 'error';

export interface AccountView {
	id: number;
	kind: 'hoster' | 'debrid';
	plugin: string;
	label: string;
	enabled: boolean;
	status: AccountStatus;
	premium: boolean;
	username: string;
	detail: string;
	error: string;
	expiresAt: string | null;
	checkedAt: string | null;
	keyHint: string;
}

export interface CarrierView {
	name: string;
	title: string;
	domains?: string[];
	freeSlots?: number;
	hosts?: number;
	accounts: AccountView[];
}

export interface CarriersResponse {
	debrids: CarrierView[];
	hosters: CarrierView[];
}

export interface CheckResult {
	url: string;
	hoster: string;
	name: string;
	size: number;
	online: 'online' | 'offline' | 'unknown';
	note: string;
}

// ---------- Collecte et déballage ----------

export interface UnpackSettings {
	auto: boolean;
	deleteArchives: boolean;
	passwords: string[];
}

export interface CollecteSettings {
	enabled: boolean;
	confirm: boolean;
	addr: string;
}
