import type { Note } from '$lib/api/client';

export type NoteFilter = { kind: 'all' } | { kind: 'pinned' } | { kind: 'secret' } | { kind: 'tag'; id: string };

export function filterNotes(notes: Note[], filter: NoteFilter, query: string): Note[] {
    const q = query.trim().toLowerCase();
    return notes.filter((n) => {
        if (filter.kind === 'pinned' && !n.is_pinned) return false;
        if (filter.kind === 'secret' && !n.is_secret) return false;
        if (filter.kind === 'tag' && !n.tags?.some((t) => t.id === filter.id)) return false;
        if (!q) return true;
        return n.title.toLowerCase().includes(q) || (!n.is_locked && !!n.body?.toLowerCase().includes(q));
    });
}
