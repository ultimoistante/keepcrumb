import { describe, expect, it } from 'vitest';
import { safeFileName, toBase64 } from './files';

describe('safeFileName', () => {
    it('keeps ordinary names', () => {
        expect(safeFileName('Report 2026.pdf')).toBe('Report 2026.pdf');
    });
    it('cannot leave the folder it is written to', () => {
        expect(safeFileName('../../etc/passwd')).toBe('_.._etc_passwd');
        expect(safeFileName('..\\x')).toBe('_x');
        expect(safeFileName('...')).toBe('attachment');
    });
});

describe('toBase64', () => {
    it('encodes the content without the data URL prefix', async () => {
        expect(await toBase64(new Blob(['crumb']))).toBe('Y3J1bWI=');
    });
});
