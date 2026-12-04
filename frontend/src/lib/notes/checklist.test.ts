import { describe, expect, it } from 'vitest';
import { previewTasks, renderTasks, toggleTask } from './checklist';
import { sanitizeHtml } from '$lib/sanitize';

const item = (text: string, checked = false, children = '') =>
    `<li data-checked="${checked}" data-type="taskItem"><label><input type="checkbox"${checked ? ' checked="checked"' : ''}><span></span></label><div><p>${text}</p>${children}</div></li>`;
const list = (...items: string[]) => `<ul data-type="taskList" class="task-list">${items.join('')}</ul>`;

const parse = (html: string) => new DOMParser().parseFromString(html, 'text/html').body;
/** "text:checked" for every item, in the order they appear. */
const state = (html: string) =>
    [...parse(html).querySelectorAll('li[data-type="taskItem"]')].map(
        (li) => `${li.querySelector(':scope > div > p')!.textContent}:${li.getAttribute('data-checked') === 'true' ? 1 : 0}`
    );

const nested = `<p>intro</p>${list(item('a', false, list(item('a1'), item('a2', false, list(item('a2x'))))), item('b'))}`;

describe('toggleTask', () => {
    it('ticks one item and keeps the rest of the note', () => {
        const out = toggleTask(nested, 4);
        expect(state(out)).toEqual(['a:0', 'a1:0', 'a2:0', 'a2x:0', 'b:1']);
        expect(out).toContain('<p>intro</p>');
        expect(parse(out).querySelectorAll('input')[4].hasAttribute('checked')).toBe(true);
    });

    it('ticking a parent ticks everything under it', () => {
        expect(state(toggleTask(nested, 0))).toEqual(['a:1', 'a1:1', 'a2:1', 'a2x:1', 'b:0']);
    });

    it('unticking a sub-item unticks its parents only', () => {
        const all = toggleTask(nested, 0);
        const out = toggleTask(all, 3);
        expect(state(out)).toEqual(['a:0', 'a1:1', 'a2:0', 'a2x:0', 'b:0']);
        expect(parse(out).querySelectorAll('input')[0].hasAttribute('checked')).toBe(false);
    });

    it('leaves the note alone for an unknown index', () => {
        expect(toggleTask(nested, 99)).toBe(nested);
    });
});

describe('renderTasks', () => {
    const html = list(item('open'), item('done', true), item('also done', true, list(item('child', true))));

    it('gathers completed items under a counted, collapsible section', () => {
        const body = parse(renderTasks(html, { interactive: true, expanded: true }));
        const done = body.querySelector('details.done-items')!;
        expect(done.hasAttribute('open')).toBe(true);
        expect(done.querySelector('summary')!.textContent).toBe('2 completed');
        expect(body.querySelectorAll(':scope > ul > li')).toHaveLength(1);
    });

    it('numbers items by their place in the stored note', () => {
        const body = parse(renderTasks(html, { interactive: true }));
        const numbered = [...body.querySelectorAll('li')].map((li) => `${li.querySelector(':scope > div > p')!.textContent}=${li.getAttribute('data-task')}`);
        expect(numbered).toEqual(['open=0', 'done=1', 'also done=2', 'child=3']);
        expect(body.querySelector('details')!.hasAttribute('open')).toBe(false);
    });

    it('disables the boxes when ticking is not possible', () => {
        const boxes = [...parse(renderTasks(html, { interactive: false })).querySelectorAll('input')];
        expect(boxes.every((b) => b.hasAttribute('disabled'))).toBe(true);
        expect(parse(renderTasks(html, { interactive: true })).querySelector('input[disabled]')).toBeNull();
    });

    it('drops the list when everything is completed', () => {
        const body = parse(renderTasks(list(item('x', true)), { interactive: true }));
        expect(body.querySelectorAll(':scope > ul')).toHaveLength(0);
        expect(body.querySelector('details li')).not.toBeNull();
    });

    it('leaves notes without lists untouched, and survives sanitising first', () => {
        expect(renderTasks('<p>hi</p>', { interactive: true })).toBe('<p>hi</p>');
        expect(state(sanitizeHtml(html))).toHaveLength(4);
    });
});

describe('previewTasks', () => {
    it('leaves completed items out and counts them across lists', () => {
        const preview = previewTasks(`${list(item('open'), item('done', true))}<p>x</p>${list(item('gone', true))}`);
        expect(preview.completed).toBe(2);
        expect(state(preview.html)).toEqual(['open:0']);
        expect(parse(preview.html).querySelector('details')).toBeNull();
        expect(parse(preview.html).querySelector('input[disabled]')).not.toBeNull();
    });
    it('counts nothing in a plain note', () => {
        expect(previewTasks('<p>hi</p>')).toEqual({ html: '<p>hi</p>', completed: 0 });
    });
});
