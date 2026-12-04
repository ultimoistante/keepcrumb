import { platform } from '$platform';

// Typed API client for the keepcrumb backend

export interface User {
    id: string;
    username: string;
    email: string;
    has_vault: boolean;
    is_admin: boolean;
    created_at: string;
}

export interface SetupStatus {
    initialized: boolean;
    allow_self_registration: boolean;
}

export interface Tag {
    id: string;
    name: string;
    emoji: string;
}

export interface Note {
    id: string;
    user_id: string;
    title: string;
    body: string | null; // null when secret and locked
    is_secret: boolean;
    is_locked: boolean;
    is_pinned: boolean;
    color: string;
    background: string; // pattern name, or ""
    tags: Tag[];
    created_at: string;
    updated_at: string;
    attachment_count: number;
}

export interface Attachment {
    id: string;
    note_id: string;
    original_name: string;
    mime_type: string;
    size: number;
    created_at: string;
}

export interface LoginResponse {
    access_token: string;
    refresh_token?: string; // only on platforms that store it themselves
    user: User;
}

let accessToken: string | null = null;

export function setAccessToken(t: string | null) {
    accessToken = t;
}
export function getAccessToken(): string | null {
    return accessToken;
}

/** One request, addressed and authorised for the current platform. */
async function send(method: string, path: string, body?: BodyInit, contentType?: string): Promise<Response> {
    const headers: Record<string, string> = { ...platform.headers };
    if (contentType) headers['Content-Type'] = contentType;
    if (accessToken) headers['Authorization'] = `Bearer ${accessToken}`;
    return fetch((await platform.apiBase()) + path, { method, headers, credentials: platform.credentials, body });
}

/** Like `send`, renewing the session once if the access token has expired. */
async function authorised(method: string, path: string, body?: BodyInit, contentType?: string, retry = true): Promise<Response> {
    const res = await send(method, path, body, contentType);
    if (res.status === 401 && retry && (await tryRefresh())) {
        return authorised(method, path, body, contentType, false);
    }
    return res;
}

async function parse<T>(res: Response): Promise<T> {
    if (!res.ok) {
        const err = await res.json().catch(() => ({ error: res.statusText }));
        throw new ApiError(res.status, err.error ?? 'Unknown error', err);
    }
    return res.json() as Promise<T>;
}

async function request<T>(method: string, path: string, body?: unknown, retry = true): Promise<T> {
    const json = body !== undefined ? JSON.stringify(body) : undefined;
    return parse<T>(await authorised(method, path, json, 'application/json', retry));
}

let refreshing: Promise<boolean> | null = null;

/** Refresh tokens are single use, so concurrent callers share one attempt. */
function tryRefresh(): Promise<boolean> {
    refreshing ??= refresh().finally(() => (refreshing = null));
    return refreshing;
}

async function refresh(): Promise<boolean> {
    try {
        const stored = platform.session ? await platform.session.load() : null;
        if (platform.session && !stored) return false;
        const res = await send('POST', '/auth/refresh', stored ? JSON.stringify({ refresh_token: stored }) : undefined, 'application/json');
        if (!res.ok || res.status === 204) {
            // Any other failure may be temporary: keep the token for later.
            if (res.status === 401) await platform.session?.clear();
            setAccessToken(null);
            return false;
        }
        const data = (await res.json()) as { access_token: string; refresh_token?: string };
        setAccessToken(data.access_token);
        if (data.refresh_token) await platform.session?.save(data.refresh_token);
        return true;
    } catch {
        setAccessToken(null);
        return false;
    }
}

export class ApiError extends Error {
    constructor(
        public readonly status: number,
        message: string,
        public readonly data: Record<string, unknown> = {}
    ) {
        super(message);
        this.name = 'ApiError';
    }
}

// ── Auth ──────────────────────────────────────────────────────────────────────

export const auth = {
    register: (username: string, email: string, password: string) =>
        request<{ message: string }>('POST', '/auth/register', { username, email, password }),

    login: async (username_or_email: string, password: string) => {
        const res = await request<LoginResponse>('POST', '/auth/login', { username_or_email, password }, false);
        setAccessToken(res.access_token);
        if (res.refresh_token) await platform.session?.save(res.refresh_token);
        return res;
    },

    /** Restores a session from the refresh token; false if there is none. */
    restore: () => tryRefresh(),

    logout: async () => {
        const stored = platform.session ? await platform.session.load() : null;
        try {
            await request<{ message: string }>('POST', '/auth/logout', stored ? { refresh_token: stored } : undefined, false);
        } finally {
            setAccessToken(null);
            await platform.session?.clear();
        }
    },

    me: () => request<User>('GET', '/auth/me'),

    setupVault: (password: string) => request<{ message: string }>('POST', '/auth/vault', { password }),

    changeVaultPassword: (old_password: string, new_password: string) =>
        request<{ message: string }>('PATCH', '/auth/vault', { old_password, new_password }),
};

// ── Notes ─────────────────────────────────────────────────────────────────────

export interface CreateNotePayload {
    title: string;
    body: string;
    is_secret: boolean;
    credential?: string;
    color?: string;
    background?: string;
    tags?: string[]; // tag IDs
}

export interface UpdateNotePayload {
    title?: string;
    body?: string;
    is_pinned?: boolean;
    is_secret?: boolean;
    color?: string;
    background?: string;
    credential?: string;
    tags?: string[]; // tag IDs; omit to leave unchanged
}

export interface SetupPayload {
    username: string;
    email: string;
    password: string;
    allow_self_registration: boolean;
    setup_token: string;
}

// ── Setup ────────────────────────────────────────────────────────────────────

export const setup = {
    status: () => request<SetupStatus>('GET', '/setup/status'),
    initialize: (payload: SetupPayload) => request<{ message: string }>('POST', '/setup', payload)
};

// ── Notes ─────────────────────────────────────────────────────────────────────

export const notes = {
    list: () => request<Note[]>('GET', '/notes'),

    get: (id: string) => request<Note>('GET', `/notes/${id}`),

    create: (payload: CreateNotePayload) => request<Note>('POST', '/notes', payload),

    update: (id: string, payload: UpdateNotePayload) =>
        request<Note>('PUT', `/notes/${id}`, payload),

    delete: (id: string) => request<{ message: string }>('DELETE', `/notes/${id}`),

    unlock: (id: string, credential: string) =>
        request<Note>('POST', `/notes/${id}/unlock`, { credential })
};

// ── Attachments ───────────────────────────────────────────────────────────────

export const attachments = {
    list: (noteId: string) =>
        request<Attachment[]>('GET', `/notes/${noteId}/attachments`),

    upload: (noteId: string, file: File) => {
        const fd = new FormData();
        fd.append('file', file, file.name);
        // No content type: fetch sets it with the multipart boundary.
        return authorised('POST', `/notes/${noteId}/attachments`, fd).then((res) => parse<Attachment>(res));
    },

    delete: (id: string) =>
        request<{ message: string }>('DELETE', `/attachments/${id}`),

    async fetchBlob(id: string): Promise<Blob> {
        const res = await authorised('GET', `/attachments/${id}/content`);
        if (!res.ok) throw new Error(`Failed to load attachment: ${res.status}`);
        return res.blob();
    },

    /**
     * Fetches an attachment with the auth header and returns a blob URL.
     * The caller must URL.revokeObjectURL() it when done.
     */
    fetchBlobUrl: async (id: string): Promise<string> => URL.createObjectURL(await attachments.fetchBlob(id)),

    /** Downloads an attachment through an authenticated fetch. */
    download: async (att: Attachment): Promise<void> => platform.saveFile(await attachments.fetchBlob(att.id), att.original_name)
};

// ── Tags ────────────────────────────────────────────────────────────────────────────────

export const tags = {
    list: () => request<Tag[]>('GET', '/tags'),

    create: (name: string, emoji: string) =>
        request<Tag>('POST', '/tags', { name, emoji }),

    update: (id: string, payload: { name?: string; emoji?: string }) =>
        request<Tag>('PUT', `/tags/${id}`, payload),

    delete: (id: string) => request<{ message: string }>('DELETE', `/tags/${id}`)
};

// ── Admin ──────────────────────────────────────────────────────────────────────

export interface AdminSettings {
    allow_self_registration: boolean;
}

export const admin = {
    listUsers: () => request<User[]>('GET', '/admin/users'),
    createUser: (payload: { username: string; email: string; password: string; is_admin: boolean }) =>
        request<User>('POST', '/admin/users', payload),
    updateUser: (id: string, payload: { username?: string; email?: string; password?: string; is_admin?: boolean }) =>
        request<User>('PUT', `/admin/users/${id}`, payload),
    deleteUser: (id: string) => request<{ message: string }>('DELETE', `/admin/users/${id}`),
    getSettings: () => request<AdminSettings>('GET', '/admin/settings'),
    setSelfRegistration: (enabled: boolean) =>
        request<AdminSettings>('PUT', '/admin/settings/self-registration', { enabled }),
};
