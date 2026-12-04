import { goto } from '$app/navigation';
import { authStore } from '$lib/stores/auth';
import { notesStore } from '$lib/stores/notes';
import { tagsStore } from '$lib/stores/tags';
import { resetView } from '$lib/stores/view';

/** Sign out and drop everything held in memory for this user. */
export async function signOut() {
    notesStore.reset();
    tagsStore.reset();
    resetView();
    await authStore.logout();
    await goto('/login');
}
