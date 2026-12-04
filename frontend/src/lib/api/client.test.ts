import { beforeEach, describe, expect, it, vi } from 'vitest';

const fake = vi.hoisted(() => {
    let token: string | null = null;
    return {
        isNative: true,
        apiBase: async () => 'https://notes.example.com/api',
        headers: { 'X-Client-Type': 'capacitor' },
        credentials: 'omit' as RequestCredentials,
        session: {
            load: async () => token,
            save: async (t: string) => void (token = t),
            clear: async () => void (token = null)
        },
        server: null,
        saveFile: async () => {}
    };
});
vi.mock('$platform', () => ({ platform: fake }));

import { ApiError, auth, notes, setAccessToken } from './client';

type Call = { url: string; init: RequestInit };
let calls: Call[];

function respond(handler: (url: string, init: RequestInit) => [number, unknown]) {
    vi.stubGlobal('fetch', async (url: string, init: RequestInit) => {
        calls.push({ url, init });
        const [status, body] = handler(url, init);
        return new Response(status === 204 ? null : JSON.stringify(body), { status });
    });
}

const refreshes = () => calls.filter((c) => c.url.endsWith('/auth/refresh'));
const bearer = (c: { init: RequestInit }) => (c.init.headers as Record<string, string>)['Authorization'];

beforeEach(async () => {
    calls = [];
    setAccessToken(null);
    await fake.session.clear();
});

describe('api client on a platform with its own session store', () => {
    it('uses the platform address, headers and credentials', async () => {
        respond(() => [200, []]);
        await notes.list();
        expect(calls[0].url).toBe('https://notes.example.com/api/notes');
        expect((calls[0].init.headers as Record<string, string>)['X-Client-Type']).toBe('capacitor');
        expect(calls[0].init.credentials).toBe('omit');
    });

    it('stores the refresh token at sign in and sends it at sign out', async () => {
        respond((url) => (url.endsWith('/login') ? [200, { access_token: 'a1', refresh_token: 'r1', user: {} }] : [200, {}]));
        await auth.login('u', 'p');
        expect(await fake.session.load()).toBe('r1');
        await auth.logout();
        expect(JSON.parse(calls[1].init.body as string)).toEqual({ refresh_token: 'r1' });
        expect(await fake.session.load()).toBeNull();
    });

    it('refreshes once for concurrent expired requests, because the token is single use', async () => {
        await fake.session.save('r1');
        respond((url, init) => {
            if (url.endsWith('/auth/refresh')) return [200, { access_token: 'a2', refresh_token: 'r2' }];
            return bearer({ init }) === 'Bearer a2' ? [200, []] : [401, { error: 'expired' }];
        });
        await Promise.all([notes.list(), notes.list(), notes.list()]);
        expect(refreshes()).toHaveLength(1);
        expect(JSON.parse(refreshes()[0].init.body as string)).toEqual({ refresh_token: 'r1' });
        expect(await fake.session.load()).toBe('r2');
    });

    it('drops the stored token only when the server refuses it', async () => {
        await fake.session.save('r1');
        respond(() => [502, { error: 'bad gateway' }]);
        expect(await auth.restore()).toBe(false);
        expect(await fake.session.load()).toBe('r1');

        respond(() => [401, { error: 'revoked' }]);
        expect(await auth.restore()).toBe(false);
        expect(await fake.session.load()).toBeNull();
    });

    it('keeps the token when the server cannot be reached', async () => {
        await fake.session.save('r1');
        vi.stubGlobal('fetch', async () => {
            throw new TypeError('network');
        });
        expect(await auth.restore()).toBe(false);
        expect(await fake.session.load()).toBe('r1');
    });

    it('does not call the server without a stored token', async () => {
        respond(() => [200, {}]);
        expect(await auth.restore()).toBe(false);
        expect(calls).toHaveLength(0);
    });

    it('reports server errors', async () => {
        respond(() => [403, { error: 'no' }]);
        await expect(notes.list()).rejects.toBeInstanceOf(ApiError);
    });
});
