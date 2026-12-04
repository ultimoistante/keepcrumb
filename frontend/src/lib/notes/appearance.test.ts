import { describe, expect, it } from 'vitest';
import { BACKGROUNDS, COLORS, appearanceStyle, noteShades } from './appearance';

const rgb = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
const luminance = (c: number[]) => {
    const [r, g, b] = c.map((v) => v / 255).map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const contrast = (a: number[], b: number[]) => {
    const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
    return (hi + 0.05) / (lo + 0.05);
};
const mix = (a: number[], b: number[], share: number) => a.map((v, i) => v * share + b[i] * (1 - share));

// The palettes' darkest-contrast text colours.
const TEXT = { light: '#0f172a', dark: '#f8fafc' } as const;

describe('note colours', () => {
    it('offers eleven colours plus none', () => {
        expect(COLORS.map((c) => c.value)).toEqual(['', 'red', 'orange', 'yellow', 'green', 'teal', 'cyan', 'blue', 'purple', 'pink', 'brown', 'grey']);
    });

    it.each(COLORS.filter((c) => c.value))('keeps text readable on $value', ({ value }) => {
        const shades = noteShades(value)!;
        for (const mode of ['light', 'dark'] as const) {
            const background = rgb(shades[mode]);
            const text = rgb(TEXT[mode]);
            expect(contrast(text, background)).toBeGreaterThanOrEqual(7);
            // Secondary text is the main colour at 80%.
            expect(contrast(mix(text, background, 0.8), background)).toBeGreaterThanOrEqual(4.5);
        }
    });

    it('accepts stored hex values and rejects anything else', () => {
        expect(noteShades('#a1b2c3')?.light).toContain('#a1b2c3');
        expect(noteShades('url(x)')).toBeNull();
        expect(noteShades('')).toBeNull();
        expect(noteShades(null)).toBeNull();
    });
});

describe('appearanceStyle', () => {
    it('is empty for a plain note', () => {
        expect(appearanceStyle('', '')).toBe('');
    });
    it('describes colour and pattern', () => {
        const style = appearanceStyle('red', 'grid');
        expect(style).toContain('--note-light:');
        expect(style).toContain('--note-dark:');
        expect(style).toContain('/backgrounds/grid.svg');
    });
    it('ignores unknown backgrounds', () => {
        expect(appearanceStyle('', '../x')).toBe('');
        expect(BACKGROUNDS).toHaveLength(9);
    });
});
