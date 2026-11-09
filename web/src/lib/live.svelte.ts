// Real-time link with the engine (SSE stream /api/v1/events).
// The browser reconnects on its own; only the link state is exposed.

export type LinkState = 'connecting' | 'open' | 'lost';

type Handler = (data: unknown) => void;

class Live {
	state = $state<LinkState>('connecting');
	version = $state('');

	#source: EventSource | null = null;
	// Internal subscriber registry: not displayed state, so no reactivity.
	#handlers = new Map<string, Set<Handler>>();

	connect() {
		if (this.#source) return;
		const src = new EventSource('/api/v1/events');
		this.#source = src;
		this.state = 'connecting';

		src.addEventListener('open', () => (this.state = 'open'));
		src.addEventListener('error', () => {
			// CONNECTING: the browser retries; CLOSED: given up (e.g. expired session).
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

	/** Subscribes to an event type; returns the unsubscribe function. */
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
