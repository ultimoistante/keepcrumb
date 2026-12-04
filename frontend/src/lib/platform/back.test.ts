import { describe, expect, it, vi } from 'vitest';
import { handleBack, type BackContext } from './back';

function context(over: Partial<BackContext>): BackContext {
    return { overlayOpen: false, path: '/', canGoBack: true, closeOverlay: vi.fn(), goBack: vi.fn(), goHome: vi.fn(), exit: vi.fn(), ...over };
}
const called = (c: BackContext) => (['closeOverlay', 'goBack', 'goHome', 'exit'] as const).filter((k) => vi.mocked(c[k]).mock.calls.length);

describe('handleBack', () => {
    it.each<[string, Partial<BackContext>, string]>([
        ['closes an open dialog first', { overlayOpen: true, path: '/settings' }, 'closeOverlay'],
        ['leaves the app from the notes', {}, 'exit'],
        ['goes back from another page', { path: '/settings' }, 'goBack'],
        ['returns to the notes when there is no history', { path: '/settings', canGoBack: false }, 'goHome'],
        ['leaves the app from the sign-in page', { path: '/login' }, 'exit']
    ])('%s', (_name, over, expected) => {
        const c = context(over);
        handleBack(c);
        expect(called(c)).toEqual([expected]);
    });
});
