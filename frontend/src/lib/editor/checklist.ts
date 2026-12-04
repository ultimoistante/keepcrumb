import type { Editor } from '@tiptap/core';
import TaskItem from '@tiptap/extension-task-item';
import { isHistoryTransaction } from '@tiptap/pm/history';
import { Fragment, type Node } from '@tiptap/pm/model';
import { Plugin, type EditorState, type Transaction } from '@tiptap/pm/state';

const NAME = 'taskItem';

/** Positions of the task items, in document order. */
export function taskPositions(doc: Node): number[] {
    const positions: number[] = [];
    doc.descendants((node, pos) => {
        if (node.type.name === NAME) positions.push(pos);
    });
    return positions;
}

/** Ticking an item ticks everything under it; unticking one unticks its parents. */
function cascade(transactions: readonly Transaction[], before: EditorState, after: EditorState): Transaction | null {
    // Undo and redo restore states that were already consistent.
    if (!transactions.some((t) => t.docChanged) || transactions.some(isHistoryTransaction)) return null;
    const tr = after.tr;
    const set = (pos: number, checked: boolean) => {
        if (tr.doc.nodeAt(pos)!.attrs.checked !== checked) tr.setNodeAttribute(pos, 'checked', checked);
    };
    for (const oldPos of taskPositions(before.doc)) {
        let pos = oldPos;
        let removed = false;
        for (const t of transactions) {
            const result = t.mapping.mapResult(pos);
            removed ||= result.deleted;
            pos = result.pos;
        }
        const node = removed ? null : after.doc.nodeAt(pos);
        if (node?.type.name !== NAME) continue;
        const checked: boolean = node.attrs.checked;
        if (checked === before.doc.nodeAt(oldPos)!.attrs.checked) continue;
        if (checked) {
            node.descendants((child, offset) => {
                if (child.type.name === NAME) set(pos + 1 + offset, true);
            });
        } else {
            const $pos = after.doc.resolve(pos);
            for (let depth = $pos.depth; depth > 0; depth--) {
                if ($pos.node(depth).type.name === NAME) set($pos.before(depth), false);
            }
        }
    }
    return tr.steps.length ? tr : null;
}

/** Moves the item at `pos`, with its sub-items, to place `toIndex` in its own list. */
export function moveTask(editor: Editor, pos: number, toIndex: number): boolean {
    const $pos = editor.state.doc.resolve(pos);
    const list = $pos.parent;
    const from = $pos.index();
    const to = Math.max(0, Math.min(toIndex, list.childCount - 1));
    if (from === to) return false;
    const items: Node[] = [];
    list.forEach((child) => items.push(child));
    items.splice(to, 0, ...items.splice(from, 1));
    editor.view.dispatch(editor.state.tr.replaceWith($pos.start(), $pos.end(), Fragment.from(items)));
    return true;
}

/** Position of the item `toIndex` in the list that holds `pos`. */
function siblingPosition(editor: Editor, pos: number, toIndex: number): number {
    const $pos = editor.state.doc.resolve(pos);
    let at = $pos.start();
    for (let i = 0; i < toIndex; i++) at += $pos.parent.child(i).nodeSize;
    return at;
}

/**
 * A handle that reorders an item among its siblings. Pointer events, because
 * the browser's own drag and drop does not work on touch screens.
 */
function dragHandle(editor: Editor, item: HTMLElement, getPos: () => number | undefined): HTMLElement {
    const handle = document.createElement('button');
    handle.type = 'button';
    handle.className = 'task-drag';
    handle.contentEditable = 'false';
    handle.setAttribute('aria-label', 'Move item (drag, or use the arrow keys)');
    handle.title = 'Drag to reorder';

    const siblings = () => Array.from(item.parentElement?.children ?? []) as HTMLElement[];
    let target: number | null = null;
    const clearMarks = () => siblings().forEach((s) => s.removeAttribute('data-drop'));

    const move = (to: number, refocus = false) => {
        const pos = getPos();
        if (pos === undefined) return;
        const place = Math.max(0, Math.min(to, siblings().length - 1));
        if (!moveTask(editor, pos, place) || !refocus) return;
        const moved = editor.view.nodeDOM(siblingPosition(editor, pos, place)) as HTMLElement | null;
        moved?.querySelector<HTMLElement>(':scope > .task-drag')?.focus();
    };

    handle.addEventListener('pointerdown', (e) => {
        e.preventDefault();
        handle.setPointerCapture(e.pointerId);
        target = siblings().indexOf(item);
        item.setAttribute('data-dragging', '');
    });
    handle.addEventListener('pointermove', (e) => {
        if (target === null) return;
        const others = siblings().filter((s) => s !== item);
        // The new place is the number of other items above the pointer.
        target = others.filter((s) => {
            const box = s.getBoundingClientRect();
            return box.top + box.height / 2 < e.clientY;
        }).length;
        clearMarks();
        if (target === siblings().indexOf(item)) return;
        if (target < others.length) others[target].setAttribute('data-drop', 'before');
        else others.at(-1)?.setAttribute('data-drop', 'after');
    });
    const finish = (commit: boolean) => {
        if (target === null) return;
        const to = target;
        target = null;
        clearMarks();
        item.removeAttribute('data-dragging');
        if (commit) move(to);
    };
    handle.addEventListener('pointerup', () => finish(true));
    handle.addEventListener('pointercancel', () => finish(false));
    handle.addEventListener('keydown', (e) => {
        if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return;
        e.preventDefault();
        move(siblings().indexOf(item) + (e.key === 'ArrowUp' ? -1 : 1), true);
    });
    return handle;
}

/** TipTap's task item, with parent/child ticking and a drag handle. */
export const Checklist = TaskItem.extend({
    addNodeView() {
        const base = this.parent!()!;
        return (props) => {
            const view = base(props);
            const item = view.dom as HTMLElement;
            const handle = dragHandle(props.editor, item, props.getPos as () => number | undefined);
            item.prepend(handle);
            return {
                ...view,
                // The handle and the drop marks are ours: ProseMirror leaves them alone.
                stopEvent: (event: Event) => handle.contains(event.target as globalThis.Node),
                ignoreMutation: (mutation) => !view.contentDOM!.contains(mutation.target)
            };
        };
    },

    addProseMirrorPlugins() {
        return [
            ...(this.parent?.() ?? []),
            new Plugin({ appendTransaction: (transactions, before, after) => cascade(transactions, before, after) })
        ];
    }
});
