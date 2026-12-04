import { afterEach, describe, expect, it } from 'vitest';
import { Editor } from '@tiptap/core';
import StarterKit from '@tiptap/starter-kit';
import TaskList from '@tiptap/extension-task-list';
import { Checklist, moveTask, taskPositions } from './checklist';

const item = (text: string, children = '') => `<li data-type="taskItem" data-checked="false"><div><p>${text}</p>${children}</div></li>`;
const list = (...items: string[]) => `<ul data-type="taskList">${items.join('')}</ul>`;

let editor: Editor;
const make = (content: string) =>
    (editor = new Editor({ extensions: [StarterKit, TaskList, Checklist.configure({ nested: true })], content }));
afterEach(() => editor?.destroy());

/** Items as "depth:text:checked". */
function outline(): string[] {
    return taskPositions(editor.state.doc).map((pos) => {
        const node = editor.state.doc.nodeAt(pos)!;
        const depth = (editor.state.doc.resolve(pos).depth - 1) / 2;
        return `${depth}:${node.firstChild!.textContent}:${node.attrs.checked ? 1 : 0}`;
    });
}
const tick = (index: number, checked: boolean) => {
    const pos = taskPositions(editor.state.doc)[index];
    editor.view.dispatch(editor.state.tr.setNodeAttribute(pos, 'checked', checked));
};
const names = () => outline().map((line) => line.split(':')[1]);

const tree = list(item('a', list(item('a1'), item('a2'))), item('b'), item('c'));

describe('ticking while editing', () => {
    it('ticking a parent ticks its sub-items', () => {
        make(tree);
        tick(0, true);
        expect(outline()).toEqual(['0:a:1', '1:a1:1', '1:a2:1', '0:b:0', '0:c:0']);
    });

    it('unticking a sub-item unticks its parent, not its siblings', () => {
        make(tree);
        tick(0, true);
        tick(2, false);
        expect(outline()).toEqual(['0:a:0', '1:a1:1', '1:a2:0', '0:b:0', '0:c:0']);
    });

    it('can be undone in one step', () => {
        make(tree);
        tick(0, true);
        editor.commands.undo();
        expect(outline().every((line) => line.endsWith(':0'))).toBe(true);
    });
});

describe('moveTask', () => {
    it('moves an item with its sub-items among its siblings', () => {
        make(tree);
        expect(moveTask(editor, taskPositions(editor.state.doc)[0], 2)).toBe(true);
        expect(names()).toEqual(['b', 'c', 'a', 'a1', 'a2']);
    });

    it('moves sub-items inside their own list', () => {
        make(tree);
        moveTask(editor, taskPositions(editor.state.doc)[2], 0);
        expect(names()).toEqual(['a', 'a2', 'a1', 'b', 'c']);
    });

    it('clamps the target and ignores a move to the same place', () => {
        make(tree);
        const last = taskPositions(editor.state.doc)[4];
        expect(moveTask(editor, last, 99)).toBe(false);
        expect(moveTask(editor, last, -5)).toBe(true);
        expect(names()[0]).toBe('c');
    });
});

describe('nesting', () => {
    it('indents and outdents with the list commands', () => {
        make(list(item('a'), item('b')));
        editor.commands.setTextSelection(taskPositions(editor.state.doc)[1] + 3);
        expect(editor.commands.sinkListItem('taskItem')).toBe(true);
        expect(outline()).toEqual(['0:a:0', '1:b:0']);
        expect(editor.commands.liftListItem('taskItem')).toBe(true);
        expect(outline()).toEqual(['0:a:0', '0:b:0']);
    });
});

describe('the handle', () => {
    it('is part of each item while editing and never saved', () => {
        make(tree);
        expect(editor.view.dom.querySelectorAll('li .task-drag')).toHaveLength(5);
        expect(editor.getHTML()).not.toContain('task-drag');
    });
});
