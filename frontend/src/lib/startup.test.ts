import { beforeEach, describe, expect, it, vi } from 'vitest';
import { get } from 'svelte/store';

const fake = vi.hoisted(() => ({
    platform: { server: null as null | { get(): Promise<string | null> } },
    status: vi.fn(),
    init: vi.fn(),
    reset: vi.fn()
}));
vi.mock('$platform', () => ({ platform: fake.platform }));
vi.mock('$lib/api/client', () => ({ setup: { status: fake.status } }));
vi.mock('$lib/stores/auth', () => ({ authStore: { init: fake.init, reset: fake.reset } }));

import { appInitialized } from '$lib/stores/appState';
import { connection, start } from './startup';

beforeEach(() => {
    vi.clearAllMocks();
    fake.platform.server = null;
    fake.status.mockResolvedValue({ initialized: true, allow_self_registration: false });
});

describe('start', () => {
    it('restores the session once the server answers', async () => {
        await start();
        expect(get(connection)).toBe('ready');
        expect(fake.init).toHaveBeenCalledOnce();
    });

    it('skips the session on a server that is not set up', async () => {
        fake.status.mockResolvedValue({ initialized: false, allow_self_registration: false });
        await start();
        expect(get(appInitialized)).toBe(false);
        expect(fake.init).not.toHaveBeenCalled();
        expect(fake.reset).toHaveBeenCalledOnce();
    });

    it('does not block the web app when the status check fails', async () => {
        fake.status.mockRejectedValue(new Error('down'));
        await start();
        expect(get(connection)).toBe('ready');
        expect(fake.init).toHaveBeenCalledOnce();
    });

    it('asks the app for a server before anything else', async () => {
        fake.platform.server = { get: async () => null };
        await start();
        expect(get(connection)).toBe('no-server');
        expect(fake.status).not.toHaveBeenCalled();
    });

    it('tells the app when its server cannot be reached', async () => {
        fake.platform.server = { get: async () => 'https://x' };
        fake.status.mockRejectedValue(new Error('down'));
        await start();
        expect(get(connection)).toBe('unreachable');
        expect(fake.init).not.toHaveBeenCalled();
    });
});
