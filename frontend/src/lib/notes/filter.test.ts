import { describe, expect, it } from 'vitest';
import type { Note } from '$lib/api/client';
import { filterNotes } from './filter';

const note = (over: Partial<Note>): Note => ({
    id: 'x', user_id: 'u', title: '', body: '', is_secret: false, is_locked: false, is_pinned: false,
    color: '', background: '', tags: [], created_at: '', updated_at: '', attachment_count: 0, ...over
});

const list = [
    note({ id: 'a', title: 'Groceries', body: '<p>milk</p>', tags: [{ id: 't1' } as Note['tags'][number]] }),
    note({ id: 'b', title: 'Bank', body: null, is_secret: true, is_locked: true }),
    note({ id: 'c', title: 'Plan', body: '<p>Milk run</p>', is_pinned: true })
];
const ids = (r: Note[]) => r.map((n) => n.id);

describe('filterNotes', () => {
    it('returns everything for "all"', () => expect(ids(filterNotes(list, { kind: 'all' }, ''))).toEqual(['a', 'b', 'c']));
    it('filters pinned', () => expect(ids(filterNotes(list, { kind: 'pinned' }, ''))).toEqual(['c']));
    it('filters secret', () => expect(ids(filterNotes(list, { kind: 'secret' }, ''))).toEqual(['b']));
    it('filters by tag', () => expect(ids(filterNotes(list, { kind: 'tag', id: 't1' }, ''))).toEqual(['a']));
    it('searches title and body, ignoring case', () => expect(ids(filterNotes(list, { kind: 'all' }, ' MILK '))).toEqual(['a', 'c']));
    it('never searches the body of a locked note', () => {
        const locked = [note({ id: 'z', title: 'T', body: 'hidden', is_secret: true, is_locked: true })];
        expect(filterNotes(locked, { kind: 'all' }, 'hidden')).toEqual([]);
    });
    it('combines filter and search', () => expect(filterNotes(list, { kind: 'pinned' }, 'bank')).toEqual([]));
});
