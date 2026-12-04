<script lang="ts">
    import Bold from "@lucide/svelte/icons/bold";
    import Code from "@lucide/svelte/icons/code";
    import Heading1 from "@lucide/svelte/icons/heading-1";
    import Heading2 from "@lucide/svelte/icons/heading-2";
    import Heading3 from "@lucide/svelte/icons/heading-3";
    import Italic from "@lucide/svelte/icons/italic";
    import Link from "@lucide/svelte/icons/link";
    import List from "@lucide/svelte/icons/list";
    import ListChecks from "@lucide/svelte/icons/list-checks";
    import IndentDecrease from "@lucide/svelte/icons/list-indent-decrease";
    import IndentIncrease from "@lucide/svelte/icons/list-indent-increase";
    import ListOrdered from "@lucide/svelte/icons/list-ordered";
    import Minus from "@lucide/svelte/icons/minus";
    import Quote from "@lucide/svelte/icons/quote";
    import Redo from "@lucide/svelte/icons/redo-2";
    import Smile from "@lucide/svelte/icons/smile";
    import SquareCode from "@lucide/svelte/icons/square-code";
    import Strikethrough from "@lucide/svelte/icons/strikethrough";
    import Table from "@lucide/svelte/icons/table";
    import Undo from "@lucide/svelte/icons/undo-2";
    import type { Editor } from "@tiptap/core";
    import Button from "./ToolbarButton.svelte";

    interface Props {
        version: number;
        onemoji: () => void;
        onlink: () => void;
        editor: Editor;
        emojiOpen?: boolean;
    }

    let { editor, emojiOpen = false, version, onemoji, onlink }: Props = $props();

    const headings = [
        { level: 1 as const, icon: Heading1 },
        { level: 2 as const, icon: Heading2 },
        { level: 3 as const, icon: Heading3 }
    ];
    const run = () => editor.chain().focus();
    const icon = "h-4 w-4";
    // Reading `version` makes these re-evaluate after every editor transaction.
    const active = (name: string, attributes?: Record<string, unknown>) => (void version, editor.isActive(name, attributes));
    const can = () => (void version, editor.can());
    const divider = "mx-0.5 h-5 w-px shrink-0 bg-border";
</script>

<div class="flex items-center gap-0.5 overflow-x-auto border-b px-2 py-1.5 sm:flex-wrap" role="toolbar" aria-label="Formatting">
    <Button label="Insert emoji" active={emojiOpen} onclick={onemoji}><Smile class={icon} /></Button>
    <span class={divider}></span>
    {#each headings as h}
        <Button label={`Heading ${h.level}`} active={active("heading", { level: h.level })} onclick={() => run().toggleHeading({ level: h.level }).run()}><h.icon class={icon} /></Button>
    {/each}
    <span class={divider}></span>
    <Button label="Bold" active={active("bold")} onclick={() => run().toggleBold().run()}><Bold class={icon} /></Button>
    <Button label="Italic" active={active("italic")} onclick={() => run().toggleItalic().run()}><Italic class={icon} /></Button>
    <Button label="Strikethrough" active={active("strike")} onclick={() => run().toggleStrike().run()}><Strikethrough class={icon} /></Button>
    <Button label="Link" active={active("link")} onclick={onlink}><Link class={icon} /></Button>
    <span class={divider}></span>
    <Button label="Bullet list" active={active("bulletList")} onclick={() => run().toggleBulletList().run()}><List class={icon} /></Button>
    <Button label="Ordered list" active={active("orderedList")} onclick={() => run().toggleOrderedList().run()}><ListOrdered class={icon} /></Button>
    <Button label="Task list (to-do)" active={active("taskList")} onclick={() => run().toggleTaskList().run()}><ListChecks class={icon} /></Button>
    <span class={divider}></span>
    <Button label="Insert table" active={active("table")} onclick={() => run().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run()}><Table class={icon} /></Button>
    <Button label="Inline code" active={active("code")} onclick={() => run().toggleCode().run()}><Code class={icon} /></Button>
    <Button label="Code block" active={active("codeBlock")} onclick={() => run().toggleCodeBlock().run()}><SquareCode class={icon} /></Button>
    <Button label="Blockquote" active={active("blockquote")} onclick={() => run().toggleBlockquote().run()}><Quote class={icon} /></Button>
    <Button label="Horizontal rule" onclick={() => run().setHorizontalRule().run()}><Minus class={icon} /></Button>
    <span class="flex-1"></span>
    <Button label="Undo" disabled={!can().undo()} onclick={() => run().undo().run()}><Undo class={icon} /></Button>
    <Button label="Redo" disabled={!can().redo()} onclick={() => run().redo().run()}><Redo class={icon} /></Button>
</div>

<!-- A row of its own, so that nesting is within reach on narrow screens. -->
{#if active("taskItem") || active("listItem")}
    {@const item = active("taskItem") ? "taskItem" : "listItem"}
    <div class="flex items-center gap-0.5 border-b bg-muted px-2 py-1" role="toolbar" aria-label="List">
        <span class="mr-1 shrink-0 text-xs text-muted-foreground">List</span>
        <Button label="Outdent" disabled={!can().liftListItem(item)} onclick={() => run().liftListItem(item).run()}><IndentDecrease class={icon} />Outdent</Button>
        <Button label="Indent" disabled={!can().sinkListItem(item)} onclick={() => run().sinkListItem(item).run()}><IndentIncrease class={icon} />Indent</Button>
    </div>
{/if}

{#if active("table")}
    <div class="flex items-center gap-0.5 overflow-x-auto border-b bg-muted px-2 py-1 sm:flex-wrap" role="toolbar" aria-label="Table">
        <span class="mr-1 shrink-0 text-xs text-muted-foreground">Table</span>
        <Button label="Add column before" onclick={() => run().addColumnBefore().run()}>+Col ←</Button>
        <Button label="Add column after" onclick={() => run().addColumnAfter().run()}>+Col →</Button>
        <Button label="Delete column" onclick={() => run().deleteColumn().run()}>−Col</Button>
        <span class={divider}></span>
        <Button label="Add row above" onclick={() => run().addRowBefore().run()}>+Row ↑</Button>
        <Button label="Add row below" onclick={() => run().addRowAfter().run()}>+Row ↓</Button>
        <Button label="Delete row" onclick={() => run().deleteRow().run()}>−Row</Button>
        <span class={divider}></span>
        <Button label="Delete table" class="text-destructive" onclick={() => run().deleteTable().run()}>Delete table</Button>
    </div>
{/if}
