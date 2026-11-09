import { api, type AuthState } from './api';

let cached: AuthState | null = null;

/** Authentication state, cached until the next change (sign-in, sign-out…). */
export async function authState(force = false): Promise<AuthState> {
	if (!cached || force) cached = await api.get<AuthState>('/auth/state');
	return cached;
}

export function setAuthState(state: AuthState | null) {
	cached = state;
}
