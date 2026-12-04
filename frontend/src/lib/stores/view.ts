import { writable } from 'svelte/store';
import type { NoteFilter } from '$lib/notes/filter';

/** What the note list shows: sidebar filter and search text. */
export const noteFilter = writable<NoteFilter>({ kind: 'all' });
export const searchQuery = writable('');
/** Set by "New note" from any page; the home page consumes it. */
export const newNoteRequested = writable(false);

export function resetView() {
    noteFilter.set({ kind: 'all' });
    searchQuery.set('');
    newNoteRequested.set(false);
}
