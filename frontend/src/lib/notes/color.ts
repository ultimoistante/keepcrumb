const NAMED: Record<string, string> = {
    yellow: '#f59e0b',
    blue: '#60a5fa',
    green: '#4ade80',
    pink: '#f472b6',
    purple: '#c084fc'
};

/** CSS colour for a note's colour field, or "" when it has none. */
export function noteColor(raw: string | null | undefined): string {
    const value = raw?.trim().toLowerCase() ?? '';
    if (NAMED[value]) return NAMED[value];
    return /^(#[0-9a-f]{3,8}|(rgb|hsl)a?\([\d\s.,%/-]+\))$/.test(value) ? value : '';
}
