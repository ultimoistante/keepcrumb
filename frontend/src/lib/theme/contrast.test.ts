// @ts-ignore -- no Node typings in the app; vitest runs this file in Node.
import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';

const css: string = readFileSync('src/app.css', 'utf8');

function tokens(selector: string): Record<string, string> {
    const start = css.indexOf(`\n    ${selector} {`);
    if (start < 0) throw new Error(`missing block ${selector}`);
    const body = css.slice(start, css.indexOf('}', start));
    return Object.fromEntries([...body.matchAll(/--([a-z-]+):\s*([^;]+);/g)].map((m) => [m[1], m[2].trim().replace(/^hsl\((.*)\)$/, '$1')]));
}

function luminance(hsl: string): number {
    const [h, s, l] = hsl.split(/\s+/).map((v) => parseFloat(v));
    const a = (s / 100) * Math.min(l / 100, 1 - l / 100);
    const channel = (n: number) => {
        const k = (n + h / 30) % 12;
        const c = l / 100 - a * Math.max(-1, Math.min(k - 3, 9 - k, 1));
        return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    };
    return 0.2126 * channel(0) + 0.7152 * channel(8) + 0.0722 * channel(4);
}

function contrast(a: string, b: string): number {
    const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
    return (hi + 0.05) / (lo + 0.05);
}

const themes = {
    'crumb light': ':root, [data-palette="crumb"]',
    'crumb dark': '.dark, .dark[data-palette="crumb"]',
    'zinc light': '[data-palette="zinc"]',
    'zinc dark': '.dark[data-palette="zinc"]',
    'teal light': '[data-palette="teal"]',
    'teal dark': '.dark[data-palette="teal"]'
};

const textPairs: [string, string][] = [
    ['foreground', 'background'],
    ['card-foreground', 'card'],
    ['popover-foreground', 'popover'],
    ['muted-foreground', 'background'],
    ['muted-foreground', 'card'],
    ['muted-foreground', 'muted'],
    ['primary-foreground', 'primary'],
    ['primary', 'background'],
    ['primary', 'card'],
    ['secondary-foreground', 'secondary'],
    ['accent-foreground', 'accent'],
    ['destructive-foreground', 'destructive'],
    ['destructive', 'card']
];

describe.each(Object.entries(themes))('%s', (_name, selector) => {
    it.each(textPairs)('%s on %s meets WCAG AA', (fg, bg) => {
        const t = tokens(selector);
        expect(t[fg], fg).toBeDefined();
        expect(t[bg], bg).toBeDefined();
        expect(contrast(t[fg], t[bg])).toBeGreaterThanOrEqual(4.5);
    });
});
