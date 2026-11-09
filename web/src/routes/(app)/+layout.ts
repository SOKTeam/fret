import { redirect } from '@sveltejs/kit';
import { resolve } from '$app/paths';
import { authState } from '#lib/auth.ts';
import type { LayoutLoad } from './$types';

// The whole app sits behind dock access.
export const load: LayoutLoad = async () => {
	const state = await authState();
	if (state.setupRequired) redirect(307, resolve('/(gate)/setup'));
	if (!state.authenticated) redirect(307, resolve('/(gate)/login'));
	return { auth: state };
};
