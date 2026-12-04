import DOMPurify from 'dompurify';

// Allowed link targets: web links, mail, and internal note references.
const SAFE_HREF = /^(?:https?:|mailto:|#note-)/i;

let hooksInstalled = false;

function installHooks() {
    if (hooksInstalled) return;
    hooksInstalled = true;
    DOMPurify.addHook('afterSanitizeAttributes', (node) => {
        if (node.tagName !== 'A') return;
        const href = node.getAttribute('href') ?? '';
        if (!SAFE_HREF.test(href)) {
            node.removeAttribute('href');
            return;
        }
        if (!href.startsWith('#')) {
            node.setAttribute('target', '_blank');
            node.setAttribute('rel', 'noopener noreferrer nofollow');
        }
    });
}

/**
 * Sanitises note HTML before it is rendered with {@html}. Keeps what TipTap
 * produces (lists, task lists, tables, code, links, data-* attributes) and
 * strips scripts, event handlers, dangerous URLs, iframes, forms and <style>.
 * On the server (SSR) it returns '' — note bodies are never rendered there.
 */
export function sanitizeHtml(html: string | null | undefined): string {
    if (!html) return '';
    if (typeof window === 'undefined') return '';
    installHooks();
    return DOMPurify.sanitize(html, {
        USE_PROFILES: { html: true },
        FORBID_TAGS: ['style', 'form', 'iframe', 'object', 'embed']
    });
}
