import { get } from 'svelte/store';
import { beforeEach, describe, expect, it } from 'vitest';
import { createPaletteStore, parsePalette } from './palette';

function memoryStorage(): Storage {
    const data = new Map<string, string>();
    return {
        getItem: (k: string) => data.get(k) ?? null,
        setItem: (k: string, v: string) => void data.set(k, v)
    } as Storage;
}

describe('palette', () => {
    let root: HTMLElement;
    let storage: Storage;
    beforeEach(() => {
        storage = memoryStorage();
        root = document.createElement('html');
    });

    it('defaults to crumb and falls back on unknown values', () => {
        expect(parsePalette(null)).toBe('crumb');
        expect(parsePalette('neon')).toBe('crumb');
        expect(parsePalette('zinc')).toBe('zinc');
    });

    it('applies the stored palette on creation', () => {
        storage.setItem('palette', 'teal');
        const store = createPaletteStore(storage, root);
        expect(get(store)).toBe('teal');
        expect(root.dataset.palette).toBe('teal');
    });

    it('persists and applies a change', () => {
        const store = createPaletteStore(storage, root);
        expect(root.dataset.palette).toBe('crumb');
        store.set('zinc');
        expect(root.dataset.palette).toBe('zinc');
        expect(storage.getItem('palette')).toBe('zinc');
    });
});
