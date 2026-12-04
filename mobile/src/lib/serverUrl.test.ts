import { describe, expect, it } from 'vitest';
import { validateServerUrl } from './serverUrl';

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
