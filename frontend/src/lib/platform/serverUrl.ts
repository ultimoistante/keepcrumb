// Plain HTTP is allowed only in dev builds (vite dev, or VITE_ALLOW_HTTP=1),
// and always for localhost. Everything else must be HTTPS: tokens and vault
// credentials travel in these requests.
const DEV_ALLOW_HTTP = import.meta.env.DEV || import.meta.env.VITE_ALLOW_HTTP === '1';

export function validateServerUrl(raw: string, allowHttp: boolean = DEV_ALLOW_HTTP): string | null {
    let u: URL;
    try {
        u = new URL(raw.trim());
    } catch {
        return 'Invalid URL';
    }
    if (u.protocol === 'https:') return null;
    if (u.protocol === 'http:' && (allowHttp || u.hostname === 'localhost' || u.hostname === '127.0.0.1')) return null;
    return 'The server address must start with https://';
}

/** Completes what the user typed: https when no scheme, no trailing slash. */
export function normalizeServerUrl(raw: string): string {
    const url = raw.trim().replace(/\/+$/, '');
    if (!url) return '';
    return /^[a-z][a-z0-9+.-]*:\/\//i.test(url) ? url : `https://${url}`;
}

/** Null when a Keepcrumb server answers at `url`, otherwise what is wrong. */
export async function checkServer(url: string): Promise<string | null> {
    try {
        const res = await fetch(`${url}/api/setup/status`, { signal: AbortSignal.timeout(8000) });
        if (!res.ok) return `The server answered with status ${res.status}.`;
        const body = await res.json().catch(() => null);
        return typeof body?.initialized === 'boolean' ? null : 'This address is not a Keepcrumb server.';
    } catch {
        return 'Could not reach the server. Check the address and your connection.';
    }
}
