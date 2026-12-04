import { goto } from '$app/navigation';
import { get } from 'svelte/store';
import { platform } from '$platform';
import { connection, start } from '$lib/startup';
import { appInitialized } from '$lib/stores/appState';
import { authStore, isAuthenticated } from '$lib/stores/auth';
import { notesStore } from '$lib/stores/notes';
import { tagsStore } from '$lib/stores/tags';
import { resetView } from '$lib/stores/view';

function forgetData() {
    notesStore.reset();
    tagsStore.reset();
    resetView();
}

/** Points the app at another server. The session belongs to the old one: drop it. */
export async function useServer(url: string) {
    if (!platform.server) return;
    if ((await platform.server.get()) !== url) {
        await platform.session?.clear();
        authStore.reset();
        forgetData();
        await platform.server.set(url);
    }
    await start();
    // Go straight to the right page: a protected one would load data without a session.
    if (get(connection) === 'ready') await goto(!get(appInitialized) ? '/setup' : get(isAuthenticated) ? '/' : '/login');
}

/** Sign out and drop everything held in memory for this user. */
export async function signOut() {
    forgetData();
    await authStore.logout();
    await goto('/login');
}
