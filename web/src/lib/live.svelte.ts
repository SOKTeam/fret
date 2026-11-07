// Liaison temps réel avec le moteur (flux SSE /api/v1/events).
// Le navigateur se reconnecte tout seul ; on expose seulement l'état de la liaison.

export type LinkState = 'connecting' | 'open' | 'lost';

type Handler = (data: unknown) => void;

class Live {
	state = $state<LinkState>('connecting');
	version = $state('');

	#source: EventSource | null = null;
	// Registre interne des abonnés : pas un état affiché, donc pas de réactivité.
	#handlers = new Map<string, Set<Handler>>();

	connect() {
		if (this.#source) return;
		const src = new EventSource('/api/v1/events');
		this.#source = src;
		this.state = 'connecting';

		src.addEventListener('open', () => (this.state = 'open'));
		src.addEventListener('error', () => {
			// CONNECTING : le navigateur réessaie ; CLOSED : abandon (ex. session expirée).
			this.state = src.readyState === EventSource.CLOSED ? 'lost' : 'connecting';
		});
		src.addEventListener('hello', (e) => {
			this.state = 'open';
			this.version = JSON.parse((e as MessageEvent).data).version ?? '';
		});
		for (const type of this.#handlers.keys()) this.#listen(type);
	}

	disconnect() {
		this.#source?.close();
		this.#source = null;
		this.state = 'connecting';
	}

	/** S'abonne à un type d'événement ; renvoie la fonction de désabonnement. */
	on(type: string, fn: Handler): () => void {
		let set = this.#handlers.get(type);
		if (!set) {
			// eslint-disable-next-line svelte/prefer-svelte-reactivity
			set = new Set();
			this.#handlers.set(type, set);
			this.#listen(type);
		}
		set.add(fn);
		return () => set.delete(fn);
	}

	#listen(type: string) {
		this.#source?.addEventListener(type, (e) => {
			const ev = JSON.parse((e as MessageEvent).data);
			for (const fn of this.#handlers.get(type) ?? []) fn(ev.data);
		});
	}
}

export const live = new Live();
