// The scene: the right-hand column of the app shell, where a screen shows its selected item
// (a parcel label on the dock, a shipment in the warehouse). A screen hands its snippet to the
// shell with useScene(); the column disappears when the screen has nothing to show.

import type { Snippet } from 'svelte';

export const scene = $state<{ content: Snippet | null }>({ content: null });

/** Shows `content` in the scene while the calling component is mounted. */
export function useScene(content: () => Snippet | null) {
	$effect(() => {
		scene.content = content();
		return () => {
			scene.content = null;
		};
	});
}
