// Typed API client for the keepcrumb backend

export interface User {
    id: string;
    username: string;
    email: string;
    has_vault: boolean;
    vault_has_pin: boolean;
    vault_has_password: boolean;
    vault_needs_migration: boolean;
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
    user: User;
}

const BASE = '/api';

let accessToken: string | null = null;

export function setAccessToken(t: string | null) {
    accessToken = t;
}
export function getAccessToken(): string | null {
    return accessToken;
}

async function request<T>(
    method: string,
    path: string,
    body?: unknown,
    retry = true
): Promise<T> {
    const headers: Record<string, string> = {
        'Content-Type': 'application/json'
    };
    if (accessToken) headers['Authorization'] = `Bearer ${accessToken}`;

    const res = await fetch(BASE + path, {
        method,
        headers,
        credentials: 'include', // send httpOnly refresh cookie
        body: body !== undefined ? JSON.stringify(body) : undefined
    });

    // Auto-refresh on 401
    if (res.status === 401 && retry) {
        const refreshed = await tryRefresh();
        if (refreshed) return request<T>(method, path, body, false);
    }

    if (!res.ok) {
        const err = await res.json().catch(() => ({ error: res.statusText }));
        throw new ApiError(res.status, err.error ?? 'Unknown error', err);
    }

    return res.json() as Promise<T>;
}

async function tryRefresh(): Promise<boolean> {
    try {
        const data = await request<{ access_token: string }>('POST', '/auth/refresh', undefined, false);
        setAccessToken(data.access_token);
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

    login: (username_or_email: string, password: string) =>
        request<LoginResponse>('POST', '/auth/login', { username_or_email, password }),

    logout: () => request<{ message: string }>('POST', '/auth/logout'),

    me: () => request<User>('GET', '/auth/me'),

    setupVault: (type: 'pin' | 'password', credential: string) =>
        request<{ message: string }>('POST', '/auth/vault', { type, credential }),

    /** Adds or replaces the PIN or the password, authorised by any current credential. */
    setVaultCredential: (type: 'pin' | 'password', old_credential: string, new_credential: string) =>
        request<{ message: string }>('PATCH', '/auth/vault', { type, old_credential, new_credential }),

    migrateVault: (pin: string, password: string, force: boolean) =>
        request<{ message: string; unreadable_notes: number }>('POST', '/auth/vault/migrate', { pin, password, force }),
};

// ── Notes ─────────────────────────────────────────────────────────────────────

export interface CreateNotePayload {
    title: string;
    body: string;
    is_secret: boolean;
    credential?: string;
    color?: string;
    tags?: string[]; // tag IDs
}

export interface UpdateNotePayload {
    title?: string;
    body?: string;
    is_pinned?: boolean;
    is_secret?: boolean;
    color?: string;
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

async function requestFormData<T>(method: string, path: string, formData: FormData, retry = true): Promise<T> {
    const headers: Record<string, string> = {};
    if (accessToken) headers['Authorization'] = `Bearer ${accessToken}`;
    // Do NOT set Content-Type — browser must set it with the multipart boundary

    const res = await fetch(BASE + path, {
        method,
        headers,
        credentials: 'include',
        body: formData
    });

    if (res.status === 401 && retry) {
        const refreshed = await tryRefresh();
        if (refreshed) return requestFormData<T>(method, path, formData, false);
    }

    if (!res.ok) {
        const err = await res.json().catch(() => ({ error: res.statusText }));
        throw new ApiError(res.status, err.error ?? 'Unknown error', err);
    }

    return res.json() as Promise<T>;
}

export const attachments = {
    list: (noteId: string) =>
        request<Attachment[]>('GET', `/notes/${noteId}/attachments`),

    upload: (noteId: string, file: File) => {
        const fd = new FormData();
        fd.append('file', file, file.name);
        return requestFormData<Attachment>('POST', `/notes/${noteId}/attachments`, fd);
    },

    delete: (id: string) =>
        request<{ message: string }>('DELETE', `/attachments/${id}`),

    /**
     * Fetches an attachment with the auth header and returns a blob URL.
     * The caller must URL.revokeObjectURL() it when done.
     */
    async fetchBlobUrl(id: string, retry = true): Promise<string> {
        const headers: Record<string, string> = {};
        if (accessToken) headers['Authorization'] = `Bearer ${accessToken}`;
        const res = await fetch(`${BASE}/attachments/${id}/content`, { headers, credentials: 'include' });
        if (res.status === 401 && retry) {
            const refreshed = await tryRefresh();
            if (refreshed) return attachments.fetchBlobUrl(id, false);
        }
        if (!res.ok) throw new Error(`Failed to load attachment: ${res.status}`);
        return URL.createObjectURL(await res.blob());
    },

    /** Downloads an attachment through an authenticated fetch. */
    async download(att: Attachment): Promise<void> {
        const url = await attachments.fetchBlobUrl(att.id);
        const a = document.createElement('a');
        a.href = url;
        a.download = att.original_name;
        document.body.appendChild(a);
        a.click();
        a.remove();
        setTimeout(() => URL.revokeObjectURL(url), 10_000);
    }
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
