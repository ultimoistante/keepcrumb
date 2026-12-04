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
