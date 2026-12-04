<script lang="ts">
    import Bold from "lucide-svelte/icons/bold";
    import Code from "lucide-svelte/icons/code";
    import Heading1 from "lucide-svelte/icons/heading-1";
    import Heading2 from "lucide-svelte/icons/heading-2";
    import Heading3 from "lucide-svelte/icons/heading-3";
    import Italic from "lucide-svelte/icons/italic";
    import Link from "lucide-svelte/icons/link";
    import List from "lucide-svelte/icons/list";
    import ListChecks from "lucide-svelte/icons/list-checks";
    import ListOrdered from "lucide-svelte/icons/list-ordered";
    import Minus from "lucide-svelte/icons/minus";
    import Quote from "lucide-svelte/icons/quote";
    import Redo from "lucide-svelte/icons/redo-2";
    import Smile from "lucide-svelte/icons/smile";
    import SquareCode from "lucide-svelte/icons/square-code";
    import Strikethrough from "lucide-svelte/icons/strikethrough";
    import Table from "lucide-svelte/icons/table";
    import Undo from "lucide-svelte/icons/undo-2";
    import { createEventDispatcher } from "svelte";
    import type { Editor } from "@tiptap/core";
    import Button from "./ToolbarButton.svelte";

    export let editor: Editor;
    export let emojiOpen = false;

    const dispatch = createEventDispatcher<{ emoji: void; link: void }>();
    const headings = [
        { level: 1 as const, icon: Heading1 },
        { level: 2 as const, icon: Heading2 },
        { level: 3 as const, icon: Heading3 }
    ];
    const run = () => editor.chain().focus();
    const icon = "h-4 w-4";
    const divider = "mx-0.5 h-5 w-px shrink-0 bg-border";
</script>

<div class="flex items-center gap-0.5 overflow-x-auto border-b px-2 py-1.5 sm:flex-wrap" role="toolbar" aria-label="Formatting">
    <Button label="Insert emoji" active={emojiOpen} on:click={() => dispatch("emoji")}><Smile class={icon} /></Button>
    <span class={divider} />
    {#each headings as h}
        <Button label={`Heading ${h.level}`} active={editor.isActive("heading", { level: h.level })} on:click={() => run().toggleHeading({ level: h.level }).run()}><svelte:component this={h.icon} class={icon} /></Button>
    {/each}
    <span class={divider} />
    <Button label="Bold" active={editor.isActive("bold")} on:click={() => run().toggleBold().run()}><Bold class={icon} /></Button>
    <Button label="Italic" active={editor.isActive("italic")} on:click={() => run().toggleItalic().run()}><Italic class={icon} /></Button>
    <Button label="Strikethrough" active={editor.isActive("strike")} on:click={() => run().toggleStrike().run()}><Strikethrough class={icon} /></Button>
    <Button label="Link" active={editor.isActive("link")} on:click={() => dispatch("link")}><Link class={icon} /></Button>
    <span class={divider} />
    <Button label="Bullet list" active={editor.isActive("bulletList")} on:click={() => run().toggleBulletList().run()}><List class={icon} /></Button>
    <Button label="Ordered list" active={editor.isActive("orderedList")} on:click={() => run().toggleOrderedList().run()}><ListOrdered class={icon} /></Button>
    <Button label="Task list (to-do)" active={editor.isActive("taskList")} on:click={() => run().toggleTaskList().run()}><ListChecks class={icon} /></Button>
    <span class={divider} />
    <Button label="Insert table" active={editor.isActive("table")} on:click={() => run().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run()}><Table class={icon} /></Button>
    <Button label="Inline code" active={editor.isActive("code")} on:click={() => run().toggleCode().run()}><Code class={icon} /></Button>
    <Button label="Code block" active={editor.isActive("codeBlock")} on:click={() => run().toggleCodeBlock().run()}><SquareCode class={icon} /></Button>
    <Button label="Blockquote" active={editor.isActive("blockquote")} on:click={() => run().toggleBlockquote().run()}><Quote class={icon} /></Button>
    <Button label="Horizontal rule" on:click={() => run().setHorizontalRule().run()}><Minus class={icon} /></Button>
    <span class="flex-1" />
    <Button label="Undo" disabled={!editor.can().undo()} on:click={() => run().undo().run()}><Undo class={icon} /></Button>
    <Button label="Redo" disabled={!editor.can().redo()} on:click={() => run().redo().run()}><Redo class={icon} /></Button>
</div>

{#if editor.isActive("table")}
    <div class="flex items-center gap-0.5 overflow-x-auto border-b bg-muted px-2 py-1 sm:flex-wrap" role="toolbar" aria-label="Table">
        <span class="mr-1 shrink-0 text-xs text-muted-foreground">Table</span>
        <Button label="Add column before" on:click={() => run().addColumnBefore().run()}>+Col ←</Button>
        <Button label="Add column after" on:click={() => run().addColumnAfter().run()}>+Col →</Button>
        <Button label="Delete column" on:click={() => run().deleteColumn().run()}>−Col</Button>
        <span class={divider} />
        <Button label="Add row above" on:click={() => run().addRowBefore().run()}>+Row ↑</Button>
        <Button label="Add row below" on:click={() => run().addRowAfter().run()}>+Row ↓</Button>
        <Button label="Delete row" on:click={() => run().deleteRow().run()}>−Row</Button>
        <span class={divider} />
        <Button label="Delete table" class="text-destructive" on:click={() => run().deleteTable().run()}>Delete table</Button>
    </div>
{/if}
