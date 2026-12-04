/** Checklists in a stored note body (the HTML written by the editor). */

const ITEM = 'li[data-type="taskItem"]';

const parse = (html: string) => new DOMParser().parseFromString(html, 'text/html').body;
const isChecked = (li: Element) => li.getAttribute('data-checked') === 'true';
const boxOf = (li: Element) => li.querySelector<HTMLInputElement>(':scope > label > input');

function setChecked(li: Element, checked: boolean) {
    li.setAttribute('data-checked', String(checked));
    const box = boxOf(li);
    if (checked) box?.setAttribute('checked', 'checked');
    else box?.removeAttribute('checked');
}

/**
 * Ticks or unticks the item number `index` (document order). Ticking takes the
 * sub-items along; unticking also unticks the parents.
 */
export function toggleTask(html: string, index: number): string {
    const body = parse(html);
    const item = body.querySelectorAll(ITEM)[index];
    if (!item) return html;
    const checked = !isChecked(item);
    setChecked(item, checked);
    if (checked) {
        item.querySelectorAll(ITEM).forEach((child) => setChecked(child, true));
    } else {
        for (let up = item.parentElement?.closest(ITEM); up; up = up.parentElement?.closest(ITEM)) setChecked(up, false);
    }
    return body.innerHTML;
}

/**
 * Prepares sanitised note HTML for reading: numbers the items for `toggleTask`
 * and gathers the completed ones of each list under "N completed". The result
 * is for display only and is never saved.
 */
export function renderTasks(html: string, options: { interactive: boolean; expanded?: boolean }): string {
    if (!html.includes('taskItem')) return html;
    const body = parse(html);

    body.querySelectorAll(ITEM).forEach((li, index) => {
        li.setAttribute('data-task', String(index));
        const box = boxOf(li);
        if (!box) return;
        box.setAttribute('aria-label', li.querySelector(':scope > div > p')?.textContent || 'Empty item');
        if (options.interactive) box.removeAttribute('disabled');
        else box.setAttribute('disabled', '');
    });

    // Only outermost lists: completed sub-items stay with their parent.
    const lists = [...body.querySelectorAll('ul[data-type="taskList"]')].filter((ul) => !ul.closest(ITEM));
    for (const list of lists) {
        const done = [...list.children].filter(isChecked);
        if (!done.length) continue;
        const doc = body.ownerDocument;
        const section = doc.createElement('details');
        section.className = 'done-items';
        if (options.expanded) section.setAttribute('open', '');
        const summary = doc.createElement('summary');
        summary.textContent = `${done.length} completed`;
        const gathered = list.cloneNode(false) as Element;
        gathered.append(...done);
        section.append(summary, gathered);
        list.after(section);
        if (!list.children.length) list.remove();
    }
    return body.innerHTML;
}

/** The list as a card shows it: completed items are only counted. */
export function previewTasks(html: string): { html: string; completed: number } {
    if (!html.includes('taskItem')) return { html, completed: 0 };
    const body = parse(renderTasks(html, { interactive: false }));
    let completed = 0;
    body.querySelectorAll('details.done-items').forEach((section) => {
        completed += section.querySelector(':scope > ul')!.children.length;
        section.remove();
    });
    return { html: body.innerHTML, completed };
}
