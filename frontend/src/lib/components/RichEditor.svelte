<script lang="ts">
    import { onMount, onDestroy, untrack } from "svelte";
    import { Editor } from "@tiptap/core";
    import StarterKit from "@tiptap/starter-kit";
    import TaskList from "@tiptap/extension-task-list";
    import TaskItem from "@tiptap/extension-task-item";
    import Placeholder from "@tiptap/extension-placeholder";
    import Link from "@tiptap/extension-link";
    import Table from "@tiptap/extension-table";
    import TableRow from "@tiptap/extension-table-row";
    import TableHeader from "@tiptap/extension-table-header";
    import TableCell from "@tiptap/extension-table-cell";

    import FileSymlink from "@lucide/svelte/icons/file-symlink";
    import Mic from "@lucide/svelte/icons/mic";
    import Paperclip from "@lucide/svelte/icons/paperclip";
    import Square from "@lucide/svelte/icons/square";
    import { toast } from "svelte-sonner";
    import { Button } from "$lib/components/ui/button";
    import { Input } from "$lib/components/ui/input";
    import { attachments as attachmentsApi, type Attachment, type Note } from "$lib/api/client";
    import Spinner from "./app/Spinner.svelte";
    import EditorToolbar from "./editor/EditorToolbar.svelte";
    import ToolbarButton from "./editor/ToolbarButton.svelte";
    import AttachmentList from "./note/AttachmentList.svelte";

    
    interface Props {
        onchange: (html: string) => void;
        onautoSave: () => void;
        onattachmentAdded: (attachment: Attachment) => void;
        onattachmentDeleted: (id: string) => void;
        // ── Props ─────────────────────────────────────────────────────────────────
        content?: string;
        editable?: boolean;
        placeholder?: string;
        noteId?: string | null;
        allNotes?: Note[];
        attachments?: Attachment[];
    }

    let {
        content = "",
        editable = true,
        placeholder = "Start writing…",
        noteId = null,
        allNotes = [],
        attachments = [], onchange, onautoSave, onattachmentAdded, onattachmentDeleted }: Props = $props();


    let editorEl: HTMLDivElement;
    let editor = $state.raw<Editor>();
    // The editor mutates in place: this counter tells the toolbar to read it again.
    let version = $state(0);
    let isInternalUpdate = false;

    // ── Emoji picker ──────────────────────────────────────────────────────────
    let showEmojiPicker = $state(false);

    // ── Link input ────────────────────────────────────────────────────────────
    let showLinkInput = $state(false);
    let linkUrl = $state("");

    // ── Note ref picker ───────────────────────────────────────────────────────
    let showNoteRefPicker = $state(false);
    let noteRefSearch = $state("");
    let filteredNotes = $derived(allNotes.filter((n) => n.title.toLowerCase().includes(noteRefSearch.toLowerCase())));

    // ── File upload ───────────────────────────────────────────────────────────
    let fileInput = $state<HTMLInputElement>();
    let uploading = $state(false);

    // ── Voice recording ───────────────────────────────────────────────────────
    let isRecording = $state(false);
    let recordingSeconds = $state(0);
    let mediaRecorder: MediaRecorder | null = null;
    let recordingChunks: Blob[] = [];
    let recordingTimer: ReturnType<typeof setInterval> | null = null;
    let mediaStream: MediaStream | null = null;

    // ─────────────────────────────────────────────────────────────────────────

    onMount(() => {
        editor = new Editor({
            element: editorEl,
            editable,
            extensions: [
                StarterKit,
                TaskList.configure({ HTMLAttributes: { class: "task-list" } }),
                TaskItem.configure({ nested: true }),
                Placeholder.configure({ placeholder }),
                Link.configure({
                    openOnClick: false,
                    autolink: true,
                    HTMLAttributes: { class: "note-link" },
                }),
                Table.configure({ resizable: false }),
                TableRow,
                TableHeader,
                TableCell,
            ],
            content: content || "",
            onTransaction: () => {
                version += 1;
            },
            onUpdate: ({ editor }) => {
                isInternalUpdate = true;
                onchange(editor.getHTML());
                setTimeout(() => {
                    isInternalUpdate = false;
                }, 0);
            },
        });
    });

    onDestroy(() => {
        editor?.destroy();
        stopRecording();
        mediaStream?.getTracks().forEach((t) => t.stop());
    });

    // Sync external content changes. Only `content` and the editor are
    // dependencies: updating the editor runs callbacks that write state.
    $effect(() => {
        const next = content;
        const current = editor;
        untrack(() => {
            if (current && !isInternalUpdate && current.getHTML() !== next) current.commands.setContent(next, false);
        });
    });

    $effect(() => {
        const next = editable;
        const current = editor;
        untrack(() => current?.setEditable(next));
    });

    // ── Emoji ─────────────────────────────────────────────────────────────────

    /** Mounts the emoji-mart picker into the panel each time it is shown. */
    function emojiPicker(node: HTMLElement) {
        let gone = false;
        (async () => {
            const { Picker } = await import("emoji-mart");
            const { default: data } = await import("@emoji-mart/data");
            if (gone) return;
            new Picker({
                data,
                theme: document.documentElement.classList.contains("dark") ? "dark" : "light",
                dynamicWidth: true,
                onEmojiSelect: (emoji: { native: string }) => {
                    editor?.chain().focus().insertContent(emoji.native).run();
                    showEmojiPicker = false;
                },
                parent: node,
            });
        })();
        return { destroy: () => (gone = true) };
    }

    function focus(node: HTMLElement) {
        node.querySelector("input")?.focus();
    }

    /** Escape closes the open panel only, not the surrounding dialog. */
    function panelKeydown(e: KeyboardEvent) {
        if (e.key !== "Escape") return;
        e.preventDefault();
        e.stopPropagation();
        showEmojiPicker = showLinkInput = showNoteRefPicker = false;
    }

    // ── Link ──────────────────────────────────────────────────────────────────

    function toggleLink() {
        if (editor?.isActive("link")) {
            editor.chain().focus().unsetLink().run();
            showLinkInput = false;
        } else {
            linkUrl = editor?.getAttributes("link").href ?? "";
            showLinkInput = !showLinkInput;
        }
    }

    function applyLink() {
        const href = linkUrl.trim();
        if (!href) {
            editor?.chain().focus().unsetLink().run();
        } else {
            const fullHref = href.startsWith("http") ? href : "https://" + href;
            editor?.chain().focus().setLink({ href: fullHref }).run();
        }
        showLinkInput = false;
        linkUrl = "";
    }

    // ── Note reference ────────────────────────────────────────────────────────

    function insertNoteRef(note: Note) {
        const href = `#note-${note.id}`;
        const sel = editor?.state.selection;
        const hasSelection = sel && sel.from !== sel.to;
        if (hasSelection) {
            editor?.chain().focus().setLink({ href }).run();
        } else {
            // Insert a ProseMirror node, not an HTML string: the title is plain text.
            editor
                ?.chain()
                .focus()
                .insertContent({
                    type: "text",
                    text: note.title || "(Untitled)",
                    marks: [{ type: "link", attrs: { href } }],
                })
                .run();
        }
        showNoteRefPicker = false;
        noteRefSearch = "";
    }

    // ── File upload ───────────────────────────────────────────────────────────

    async function handleFileSelected(event: Event) {
        const input = event.target as HTMLInputElement;
        const file = input.files?.[0];
        if (!file) return;
        input.value = "";
        await uploadFile(file);
    }

    async function uploadFile(file: File) {
        uploading = true;
        let targetNoteId = noteId;

        if (!targetNoteId) {
            onautoSave();
            // Wait up to 5 s for the parent to populate noteId via prop update
            const start = Date.now();
            while (!noteId && Date.now() - start < 5000) {
                await new Promise((r) => setTimeout(r, 100));
            }
            targetNoteId = noteId;
        }

        if (!targetNoteId) {
            uploading = false;
            toast.error("Please save the note first before attaching files.");
            return;
        }

        try {
            const att = await attachmentsApi.upload(targetNoteId, file);
            onattachmentAdded(att);
        } catch (e) {
            toast.error("Upload failed: " + (e instanceof Error ? e.message : "unknown error"));
        } finally {
            uploading = false;
        }
    }

    // ── Voice recording ───────────────────────────────────────────────────────

    async function toggleRecording() {
        if (isRecording) {
            stopRecording();
        } else {
            await startRecording();
        }
    }

    async function startRecording() {
        try {
            mediaStream = await navigator.mediaDevices.getUserMedia({ audio: true });
        } catch {
            toast.error("Microphone access denied or not available.");
            return;
        }
        const mimeType = MediaRecorder.isTypeSupported("audio/webm;codecs=opus") ? "audio/webm;codecs=opus" : MediaRecorder.isTypeSupported("audio/ogg;codecs=opus") ? "audio/ogg;codecs=opus" : "audio/webm";

        recordingChunks = [];
        mediaRecorder = new MediaRecorder(mediaStream, { mimeType });
        mediaRecorder.ondataavailable = (e) => {
            if (e.data.size > 0) recordingChunks.push(e.data);
        };
        mediaRecorder.onstop = async () => {
            const ext = mimeType.includes("ogg") ? "ogg" : "webm";
            const blob = new Blob(recordingChunks, { type: mimeType });
            const ts = new Date().toISOString().replace(/[:.]/g, "-");
            const file = new File([blob], `recording-${ts}.${ext}`, { type: mimeType });
            await uploadFile(file);
        };
        mediaRecorder.start();
        isRecording = true;
        recordingSeconds = 0;
        recordingTimer = setInterval(() => (recordingSeconds += 1), 1000);
    }

    function stopRecording() {
        if (recordingTimer) clearInterval(recordingTimer);
        recordingTimer = null;
        if (mediaRecorder?.state !== "inactive") mediaRecorder?.stop();
        mediaStream?.getTracks().forEach((t) => t.stop());
        mediaStream = null;
        isRecording = false;
    }

    function formatSeconds(s: number): string {
        const m = Math.floor(s / 60)
            .toString()
            .padStart(2, "0");
        const sec = (s % 60).toString().padStart(2, "0");
        return `${m}:${sec}`;
    }

</script>

{#if editor && editable}
    <EditorToolbar {editor} {version} emojiOpen={showEmojiPicker} onemoji={() => { showEmojiPicker = !showEmojiPicker; showLinkInput = false; }} onlink={() => { toggleLink(); showEmojiPicker = false; }} />

    {#if showEmojiPicker}
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="emoji-panel border-b p-2" use:emojiPicker onkeydown={panelKeydown}></div>
    {/if}

    {#if showLinkInput}
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="flex gap-2 border-b p-2" use:focus onkeydown={panelKeydown}>
            <Input class="h-9" placeholder="https://…" aria-label="Link address" bind:value={linkUrl} onkeydown={(e) => e.key === "Enter" && (e.preventDefault(), applyLink())} />
            <Button size="sm" onclick={applyLink}>Apply</Button>
        </div>
    {/if}
{/if}

<div bind:this={editorEl} class="prose prose-sm note-prose max-w-none px-4 py-3 min-h-[160px] break-words focus-within:outline-none [&_.ProseMirror]:outline-none [&_.ProseMirror]:min-h-[140px]"></div>

{#if editable}
    <div class="flex flex-wrap items-center gap-1 border-t px-2 py-1.5">
        <ToolbarButton label="Link to another note" active={showNoteRefPicker} onclick={() => (showNoteRefPicker = !showNoteRefPicker)}>
            <FileSymlink class="h-4 w-4" />Note
        </ToolbarButton>

        <input type="file" class="hidden" bind:this={fileInput} onchange={handleFileSelected} />
        <ToolbarButton label="Attach file" disabled={uploading} onclick={() => fileInput?.click()}>
            {#if uploading}
                <Spinner />Uploading…
            {:else}
                <Paperclip class="h-4 w-4" />File
            {/if}
        </ToolbarButton>

        <ToolbarButton label={isRecording ? "Stop recording" : "Record voice memo"} class={isRecording ? "text-destructive" : ""} onclick={toggleRecording}>
            {#if isRecording}
                <Square class="h-4 w-4 animate-pulse fill-current" />{formatSeconds(recordingSeconds)}
            {:else}
                <Mic class="h-4 w-4" />Voice
            {/if}
        </ToolbarButton>
    </div>

    {#if showNoteRefPicker}
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="grid gap-2 border-t p-2" use:focus onkeydown={panelKeydown}>
            <Input class="h-9" placeholder="Search notes…" aria-label="Search notes to link" bind:value={noteRefSearch} />
            <div class="max-h-40 overflow-y-auto">
                {#each filteredNotes as n (n.id)}
                    <button type="button" class="block w-full truncate rounded-md px-2 py-1.5 text-left text-sm hover:bg-accent" onclick={() => insertNoteRef(n)}>{n.title || "(Untitled)"}</button>
                {:else}
                    <p class="p-2 text-center text-xs text-muted-foreground">No notes found</p>
                {/each}
            </div>
        </div>
    {/if}

    {#if attachments.length}
        <div class="border-t p-3">
            <AttachmentList {attachments} removable ondeleted={onattachmentDeleted} />
        </div>
    {/if}
{/if}

<style>
    .emoji-panel :global(em-emoji-picker) {
        width: 100%;
        max-width: none;
        height: 18rem;
        min-height: 0;
    }
    :global(.ProseMirror p.is-editor-empty:first-child::before) {
        content: attr(data-placeholder);
        float: left;
        color: var(--muted-foreground);
        pointer-events: none;
        height: 0;
    }
    :global(.task-list) {
        list-style: none;
        padding-left: 0;
    }
    :global(.task-list li) {
        display: flex;
        align-items: flex-start;
        gap: 0.4rem;
    }
    :global(.task-list li > label) {
        display: flex;
        align-items: center;
        gap: 0.4rem;
        cursor: pointer;
        margin-top: 0.1rem;
    }
    :global(.ProseMirror table) {
        border-collapse: collapse;
        width: 100%;
        margin: 0.5rem 0;
        table-layout: fixed;
    }
    :global(.ProseMirror table td, .ProseMirror table th) {
        border: 1px solid var(--border);
        padding: 0.3rem 0.5rem;
        min-width: 2rem;
        vertical-align: top;
    }
    :global(.ProseMirror table th) {
        background: var(--muted);
        font-weight: 600;
    }
    :global(.ProseMirror .note-link) {
        color: var(--primary);
        text-decoration: underline;
        cursor: pointer;
    }
    :global(.selectedCell) {
        background: color-mix(in srgb, var(--primary) 10%, transparent);
    }
</style>
