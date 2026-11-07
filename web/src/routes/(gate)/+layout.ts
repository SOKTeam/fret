import { redirect } from '@sveltejs/kit';
import { resolve } from '$app/paths';
import { authState } from '#lib/auth.ts';
import type { LayoutLoad } from './$types';

// Écrans d'accès : inutiles si l'on est déjà entré au quai.
export const load: LayoutLoad = async ({ url }) => {
	const state = await authState(true);
	if (state.authenticated) redirect(307, resolve('/(app)'));
	if (state.setupRequired && url.pathname !== resolve('/(gate)/setup'))
		redirect(307, resolve('/(gate)/setup'));
	if (!state.setupRequired && url.pathname === resolve('/(gate)/setup'))
		redirect(307, resolve('/(gate)/login'));
	return { state };
};
