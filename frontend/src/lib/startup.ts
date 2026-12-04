import { writable } from 'svelte/store';
import { platform } from '$platform';
import { setup } from '$lib/api/client';
import { allowSelfRegistration, appInitialized } from '$lib/stores/appState';
import { authStore } from '$lib/stores/auth';

export type Connection = 'checking' | 'no-server' | 'unreachable' | 'ready';

export const connection = writable<Connection>('checking');

/** Finds the server, learns its state and restores the session. */
export async function start(): Promise<void> {
    connection.set('checking');
    if (platform.server && !(await platform.server.get())) {
        authStore.reset();
        connection.set('no-server');
        return;
    }
    let initialized = true; // if the check fails, do not block the web app
    try {
        const status = await setup.status();
        initialized = status.initialized;
        allowSelfRegistration.set(status.allow_self_registration);
    } catch {
        if (platform.server) {
            connection.set('unreachable');
            return;
        }
    }
    appInitialized.set(initialized);
    if (initialized) await authStore.init();
    else authStore.reset();
    connection.set('ready');
}
