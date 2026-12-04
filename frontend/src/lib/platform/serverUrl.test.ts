import { describe, expect, it, vi } from 'vitest';
import { checkServer, normalizeServerUrl, validateServerUrl } from './serverUrl';

describe('validateServerUrl', () => {
    it('accepts https', () => {
        expect(validateServerUrl('https://notes.example.com', false)).toBeNull();
    });
    it('accepts http only for localhost unless allowed', () => {
        expect(validateServerUrl('http://localhost:8080', false)).toBeNull();
        expect(validateServerUrl('http://127.0.0.1:8080', false)).toBeNull();
        expect(validateServerUrl('http://192.168.1.10:8080', false)).toMatch(/https/);
        expect(validateServerUrl('http://192.168.1.10:8080', true)).toBeNull();
    });
    it('rejects other schemes and garbage', () => {
        expect(validateServerUrl('ftp://x', true)).not.toBeNull();
        expect(validateServerUrl('javascript:alert(1)', true)).not.toBeNull();
        expect(validateServerUrl('not a url', true)).not.toBeNull();
    });
});

describe('normalizeServerUrl', () => {
    it('adds https and drops trailing slashes', () => {
        expect(normalizeServerUrl('  notes.example.com// ')).toBe('https://notes.example.com');
        expect(normalizeServerUrl('http://localhost:8080/')).toBe('http://localhost:8080');
    });
    it('keeps an empty address empty', () => {
        expect(normalizeServerUrl('   ')).toBe('');
    });
    it('leaves other schemes alone so validation can refuse them', () => {
        expect(normalizeServerUrl('ftp://x')).toBe('ftp://x');
    });
});

describe('checkServer', () => {
    const answer = (status: number, body: string) => vi.stubGlobal('fetch', async () => new Response(body, { status }));
    it('accepts a Keepcrumb server', async () => {
        answer(200, '{"initialized":false}');
        expect(await checkServer('https://x')).toBeNull();
    });
    it('rejects other sites, errors and silence', async () => {
        answer(200, '<html></html>');
        expect(await checkServer('https://x')).toMatch(/not a Keepcrumb/);
        answer(400, '{}');
        expect(await checkServer('https://x')).toMatch(/400/);
        vi.stubGlobal('fetch', async () => Promise.reject(new TypeError('down')));
        expect(await checkServer('https://x')).toMatch(/reach/);
    });
});
