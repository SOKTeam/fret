import { api, type AuthState } from './api';

let cached: AuthState | null = null;

/** État d'authentification, mis en cache jusqu'au prochain changement (connexion, déconnexion…). */
export async function authState(force = false): Promise<AuthState> {
	if (!cached || force) cached = await api.get<AuthState>('/auth/state');
	return cached;
}

export function setAuthState(state: AuthState | null) {
	cached = state;
}
