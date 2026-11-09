// API error messages in the chosen language: the error code is translated when known,
// otherwise the server message (in English) is shown as is.

import type { ApiError } from './api.ts';
import { i18n, t } from './i18n/index.svelte.ts';

export function errorMessage(err: ApiError): string {
	const key = `error.${err.code}`;
	return i18n.has(key) ? t(key) : err.message;
}
