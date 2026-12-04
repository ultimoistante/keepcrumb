/** Colours and background patterns a note can have. */

export const COLORS = [
    { value: '', label: 'Default' },
    { value: 'red', label: 'Red', light: '#fbc4be', dark: '#6e1a2e' },
    { value: 'orange', label: 'Orange', light: '#f9c5ab', dark: '#692b17' },
    { value: 'yellow', label: 'Yellow', light: '#fff3b0', dark: '#5c3a06' },
    { value: 'green', label: 'Green', light: '#dcf3cf', dark: '#234636' },
    { value: 'teal', label: 'Teal', light: '#b9e2d9', dark: '#0d4b47' },
    { value: 'cyan', label: 'Cyan', light: '#d2e5ee', dark: '#1d4a59' },
    { value: 'blue', label: 'Blue', light: '#bcd3ee', dark: '#284255' },
    { value: 'purple', label: 'Purple', light: '#dac9e4', dark: '#472e5b' },
    { value: 'pink', label: 'Pink', light: '#f6dbe0', dark: '#613344' },
    { value: 'brown', label: 'Brown', light: '#e9e0cf', dark: '#453e35' },
    { value: 'grey', label: 'Grey', light: '#e6e6ea', dark: '#393c40' }
] as const;

export const BACKGROUNDS = [
    { value: '', label: 'No pattern' },
    { value: 'lines', label: 'Lines', size: '100% 28px', thumb: '100% 9px', repeat: 'repeat' },
    { value: 'grid', label: 'Grid', size: '24px 24px', thumb: '11px 11px', repeat: 'repeat' },
    { value: 'dots', label: 'Dots', size: '20px 20px', thumb: '9px 9px', repeat: 'repeat' },
    { value: 'waves', label: 'Waves', size: '120px 40px', thumb: '40px 14px', repeat: 'repeat' },
    { value: 'hills', label: 'Hills', size: '360px 120px', thumb: '56px 19px', repeat: 'repeat-x' },
    { value: 'mountains', label: 'Mountains', size: '320px 130px', thumb: '50px 20px', repeat: 'repeat-x' },
    { value: 'leaves', label: 'Leaves', size: '110px 110px', thumb: '44px 44px', repeat: 'repeat' },
    { value: 'crumbs', label: 'Crumbs', size: '90px 90px', thumb: '36px 36px', repeat: 'repeat' }
] as const;

const HEX = /^#(?:[0-9a-f]{3}|[0-9a-f]{6})$/;

/** Light and dark background for a note's colour field, or null when it has none. */
export function noteShades(raw: string | null | undefined): { light: string; dark: string } | null {
    const value = raw?.trim().toLowerCase() ?? '';
    // Hex values may have been stored through the API: tint the card with them.
    if (HEX.test(value)) {
        return { light: `color-mix(in srgb, ${value} 30%, white)`, dark: `color-mix(in srgb, ${value} 35%, #111)` };
    }
    const found = COLORS.find((c) => c.value === value);
    return found && 'light' in found ? { light: found.light, dark: found.dark } : null;
}

/** Inline style for an element carrying the `note-surface` class. */
export function appearanceStyle(color: string | null | undefined, background: string | null | undefined, thumbnail = false): string {
    const out: string[] = [];
    const shades = noteShades(color);
    if (shades) out.push(`--note-light:${shades.light}`, `--note-dark:${shades.dark}`);
    const pattern = BACKGROUNDS.find((b) => b.value === background);
    if (pattern && 'size' in pattern) {
        // Landscapes sit on the bottom edge, the other patterns start at the top.
        const position = pattern.repeat === 'repeat-x' ? 'left bottom' : 'left top';
        out.push(`--note-pattern:url('/backgrounds/${pattern.value}.svg') ${position} / ${thumbnail ? pattern.thumb : pattern.size} ${pattern.repeat}`);
    }
    return out.join(';');
}

/** Classes that go with `appearanceStyle`. */
export function appearanceClass(color: string | null | undefined, background: string | null | undefined): string {
    const classes = ['note-surface'];
    if (noteShades(color)) classes.push('note-tinted');
    if (BACKGROUNDS.some((b) => b.value && b.value === background)) classes.push('note-patterned');
    return classes.join(' ');
}
