import { describe, expect, it } from 'vitest';
import { shortDate } from './format';

describe('shortDate', () => {
    const now = new Date(2026, 11, 4, 18, 0);
    it('shows the time for today', () => expect(shortDate(new Date(2026, 11, 4, 9, 5).toISOString(), now, 'en-GB')).toBe('09:05'));
    it('shows day and month within the year', () => expect(shortDate(new Date(2026, 10, 28).toISOString(), now, 'en-GB')).toBe('28 Nov'));
    it('adds the year otherwise', () => expect(shortDate(new Date(2025, 0, 2).toISOString(), now, 'en-GB')).toBe('2 Jan 2025'));
    it('returns an empty string for an invalid date', () => expect(shortDate('', now)).toBe(''));
});
