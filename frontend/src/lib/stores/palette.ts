import { writable } from 'svelte/store';

export const PALETTES = [
    { id: 'crumb', label: 'Crumb', description: 'Warm neutrals, logo orange' },
    { id: 'zinc', label: 'Zinc', description: 'Monochrome' },
    { id: 'teal', label: 'Teal', description: 'Cool slate, teal accent' }
] as const;

export type Palette = (typeof PALETTES)[number]['id'];

const KEY = 'palette';

export function parsePalette(value: string | null): Palette {
    return PALETTES.some((p) => p.id === value) ? (value as Palette) : 'crumb';
}

/** Colour palette, independent from the light/dark mode. Kept in this browser. */
export function createPaletteStore(storage: Storage | null, root: HTMLElement | null) {
    const initial = parsePalette(storage?.getItem(KEY) ?? null);
    const { subscribe, set } = writable<Palette>(initial);
    if (root) root.dataset.palette = initial;

    return {
        subscribe,
        set(value: Palette) {
            storage?.setItem(KEY, value);
            if (root) root.dataset.palette = value;
            set(value);
        }
    };
}

const inBrowser = typeof window !== 'undefined';

export const palette = createPaletteStore(inBrowser ? (window.localStorage ?? null) : null, inBrowser ? document.documentElement : null);
