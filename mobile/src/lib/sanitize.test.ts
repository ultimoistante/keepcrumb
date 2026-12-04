import { describe, expect, it } from 'vitest';
import { sanitizeHtml } from './sanitize';

describe('sanitizeHtml', () => {
    it('removes scripts and event handlers', () => {
        const out = sanitizeHtml('<p onclick="x()">hi</p><script>alert(1)</script><img src="x" onerror="alert(1)">');
        expect(out).not.toMatch(/script|onclick|onerror/i);
        expect(out).toContain('<p>hi</p>');
    });

    it('drops javascript: links, keeps note references and https links', () => {
        const out = sanitizeHtml(
            '<a href="javascript:alert(1)">a</a><a href="#note-abc">b</a><a href="https://x.io">c</a>'
        );
        expect(out).not.toContain('javascript:');
        expect(out).toContain('href="#note-abc"');
        expect(out).toContain('href="https://x.io"');
        expect(out).toContain('rel="noopener noreferrer nofollow"');
    });

    it('keeps TipTap task lists and tables', () => {
        const html =
            '<ul data-type="taskList"><li data-type="taskItem" data-checked="true"><label><input type="checkbox" checked="checked"><span></span></label><div><p>done</p></div></li></ul>' +
            '<table><tbody><tr><td><p>c</p></td></tr></tbody></table>';
        const out = sanitizeHtml(html);
        expect(out).toContain('data-type="taskItem"');
        expect(out).toContain('type="checkbox"');
        expect(out).toContain('<table>');
    });

    it('removes iframes, forms and style elements', () => {
        const out = sanitizeHtml('<iframe src="//x"></iframe><form action="//x"><b>b</b></form><style>*{}</style>');
        expect(out).not.toMatch(/iframe|<form|<style/i);
        expect(out).toContain('<b>b</b>');
    });

    it('returns an empty string for null/undefined', () => {
        expect(sanitizeHtml(null)).toBe('');
        expect(sanitizeHtml(undefined)).toBe('');
    });
});
