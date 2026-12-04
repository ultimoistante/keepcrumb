<script lang="ts">
    import { sanitizeHtml } from "$lib/sanitize";
    import Lock from "lucide-svelte/icons/lock";
    import Pencil from "lucide-svelte/icons/pencil";
    import TriangleAlert from "lucide-svelte/icons/triangle-alert";
    import { createEventDispatcher } from "svelte";
    import { Button } from "$lib/components/ui/button";
    import * as Dialog from "$lib/components/ui/dialog";
    import { Input } from "$lib/components/ui/input";
    import { Label } from "$lib/components/ui/label";
    import { Switch } from "$lib/components/ui/switch";
    import FormMessage from "./app/FormMessage.svelte";
    import Spinner from "./app/Spinner.svelte";
    import AttachmentList from "./note/AttachmentList.svelte";
    import ColorPicker from "./note/ColorPicker.svelte";
    import TagPicker from "./note/TagPicker.svelte";
    import { notesStore } from "$lib/stores/notes";
    import { currentUser } from "$lib/stores/auth";
    import { tagsStore } from "$lib/stores/tags";
    import RichEditor from "./RichEditor.svelte";
    import { attachments as attachmentsApi, type Attachment, type Note, type Tag } from "$lib/api/client";

    export let note: Note | null = null; // null = create mode
    export let open: boolean = false;

    const dispatch = createEventDispatcher<{ close: void; openNote: Note }>();

    // Form state
    let title = "";
    let body = "";
    let isSecret = false;
    let color = "";
    let credential = "";
    let saving = false;
    let error = "";

    // Tags
    let noteTags: Tag[] = [];

    // Attachments
    let noteAttachments: Attachment[] = [];
    let currentNoteId: string | null = null;

    // View vs edit mode (only relevant for existing notes)
    let editMode = false;

    // Reset form when modal opens — tracked with a prev-value guard so that
    // reactive updates to `note` (e.g. store re-emissions) never reset editMode
    // while the modal is already open and the user may be editing.
    let _prevOpen = false;
    $: if (open !== _prevOpen) {
        _prevOpen = open;
        if (open) {
            if (note) {
                title = note.title;
                body = note.body ?? "";
                isSecret = note.is_secret;
                color = note.color;
                noteTags = [...(note.tags ?? [])];
                editMode = false; // always start in view mode for existing notes
                currentNoteId = note.id;
                // Load attachments for this note
                noteAttachments = [];
                attachmentsApi
                    .list(note.id)
                    .then((a) => (noteAttachments = a))
                    .catch(() => {});
            } else {
                title = "";
                body = "";
                isSecret = false;
                color = "";
                noteTags = [];
                editMode = true; // create mode is always "edit"
                currentNoteId = null;
                noteAttachments = [];
            }
            credential = "";
            error = "";
        }
    }

    $: hasVault = $currentUser?.has_vault ?? false;

    // Whether user is toggling the secret state compared to original
    $: secretStateChanged = note ? isSecret !== note.is_secret : false;

    async function save() {
        error = "";
        saving = true;
        try {
            if (note) {
                // Update existing note
                const payload: Record<string, unknown> = { title, body, color, tags: noteTags.map((t) => t.id) };
                if (secretStateChanged) {
                    if (!credential) {
                        error = "Enter your vault credential to change the secret state.";
                        saving = false;
                        return;
                    }
                    payload.is_secret = isSecret;
                    payload.credential = credential;
                } else if (note.is_secret && credential) {
                    payload.credential = credential;
                }
                await notesStore.update(note.id, payload);
                dispatch("close");
            } else if (currentNoteId) {
                // Auto-save already created the note (e.g. a file was attached before
                // the user clicked Save). Update it with the final title, body, tags
                // and colour instead of creating a duplicate.
                if (isSecret && !credential) {
                    error = "Please enter your vault credential to create a secret note.";
                    return;
                }
                const payload: Record<string, unknown> = {
                    title: title || "Untitled",
                    body,
                    color,
                    tags: noteTags.map((t) => t.id),
                };
                if (isSecret) {
                    payload.is_secret = true;
                    payload.credential = credential;
                }
                await notesStore.update(currentNoteId, payload);
                dispatch("close");
            } else {
                // Create new note
                if (isSecret && !credential) {
                    error = "Please enter your vault credential to create a secret note.";
                    return;
                }
                const created = await notesStore.create({
                    title,
                    body,
                    is_secret: isSecret,
                    color,
                    tags: noteTags.map((t) => t.id),
                    ...(isSecret ? { credential } : {}),
                });
                // Expose the new note's id so pending file uploads can proceed
                currentNoteId = created.id;
                dispatch("close");
            }
        } catch (e: unknown) {
            error = e instanceof Error ? e.message : "Failed to save note";
        } finally {
            saving = false;
        }
    }

    async function handleAutoSave() {
        // Called by RichEditor when a file is dropped on an unsaved note.
        // Save the note first so we have an id for the upload.
        if (currentNoteId) return; // already saved
        error = "";
        saving = true;
        try {
            const created = await notesStore.create({
                title: title || "Untitled",
                // Never store the plaintext of a note marked secret: the body
                // is sent, encrypted, by the final save.
                body: isSecret ? "" : body,
                is_secret: false,
                color,
            });
            currentNoteId = created.id;
        } catch (e: unknown) {
            error = e instanceof Error ? e.message : "Auto-save failed";
        } finally {
            saving = false;
        }
    }

    function handleAttachmentAdded(att: Attachment) {
        noteAttachments = [...noteAttachments, att];
        // Keep the note card badge in sync immediately (no need to wait for save)
        if (currentNoteId) notesStore.patchAttachmentCount(currentNoteId, 1);
    }

    function handleAttachmentDeleted(id: string) {
        noteAttachments = noteAttachments.filter((a) => a.id !== id);
        if (currentNoteId) notesStore.patchAttachmentCount(currentNoteId, -1);
    }

    /**
     * Intercept clicks on note-reference links rendered in view mode.
     * Links use href="#note-{id}".
     */
    function handleViewClick(event: MouseEvent) {
        const target = event.target as HTMLElement;
        const anchor = target.closest("a") as HTMLAnchorElement | null;
        if (!anchor) return;
        const href = anchor.getAttribute("href") ?? "";
        if (href.startsWith("#note-")) {
            event.preventDefault();
            const targetId = href.slice(6); // strip "#note-"
            const targetNote = $notesStore.find((n) => n.id === targetId);
            if (targetNote) dispatch("openNote", targetNote);
        }
    }

    function close() {
        dispatch("close");
    }
</script>

<Dialog.Root {open} onOpenChange={(next) => !next && close()} closeOnOutsideClick={!editMode}>
    <Dialog.Content class="flex max-h-[94vh] w-[calc(100%-1rem)] max-w-3xl flex-col gap-0 overflow-hidden rounded-lg p-0">
        <div class="flex items-center gap-2 border-b py-3 pl-4 pr-12">
            {#if editMode}
                <Dialog.Title class="sr-only">{note ? "Edit note" : "New note"}</Dialog.Title>
                <Input type="text" placeholder="Note title" aria-label="Note title" class="text-lg font-semibold" bind:value={title} />
            {:else}
                <Dialog.Title class="line-clamp-2 min-w-0 flex-1 break-words py-1.5 text-xl leading-snug">{title || "Untitled"}</Dialog.Title>
                {#if note}
                    <Button variant="ghost" size="icon" class="h-8 w-8 shrink-0" title="Edit note" aria-label="Edit note" on:click={() => (editMode = true)}>
                        <Pencil class="h-4 w-4" />
                    </Button>
                {/if}
            {/if}
        </div>

        <div class="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4">
            {#if editMode}
                <div class="shrink-0 overflow-hidden rounded-md border border-input">
                    <RichEditor content={body} editable={true} placeholder="Write something…" noteId={currentNoteId} allNotes={$notesStore} attachments={noteAttachments} on:change={(e) => (body = e.detail)} on:autoSave={handleAutoSave} on:attachmentAdded={(e) => handleAttachmentAdded(e.detail)} on:attachmentDeleted={(e) => handleAttachmentDeleted(e.detail)} />
                </div>

                <div class="grid gap-2">
                    <span class="text-sm font-medium">Colour</span>
                    <ColorPicker bind:value={color} />
                </div>

                <div class="grid gap-2">
                    <span class="text-sm font-medium">Tags</span>
                    <TagPicker bind:selected={noteTags} on:error={(e) => (error = e.detail)} />
                </div>

                {#if !hasVault}
                    <FormMessage tone="warning">
                        <span class="flex items-start gap-2">
                            <TriangleAlert class="mt-0.5 h-4 w-4 shrink-0" />
                            <span>To create secret notes, first set your PIN or vault password in <strong>Settings</strong>.</span>
                        </span>
                    </FormMessage>
                {:else}
                    <div class="grid gap-3 rounded-md border p-3">
                        <div class="flex items-center justify-between gap-3">
                            <Label for="secret-switch" class="flex cursor-pointer items-center gap-2">
                                <Lock class="h-4 w-4" />
                                {isSecret ? "Secret note (encrypted)" : "Make this a secret note"}
                            </Label>
                            <Switch id="secret-switch" bind:checked={isSecret} />
                        </div>
                        {#if isSecret || note?.is_secret}
                            <div class="grid gap-2">
                                <Label for="cred-input" class="leading-snug">
                                    {#if secretStateChanged}
                                        {isSecret ? "Enter vault credential to encrypt this note" : "Enter vault credential to decrypt and un-secret this note"}
                                    {:else}
                                        Vault credential (required to save changes to a secret note)
                                    {/if}
                                </Label>
                                <Input id="cred-input" type="password" placeholder="Vault PIN or password" bind:value={credential} autocomplete="off" />
                                {#if secretStateChanged && isSecret}
                                    <p class="text-xs text-muted-foreground">The note body will be encrypted on the server with your vault key. Attachments are not encrypted.</p>
                                {/if}
                            </div>
                        {/if}
                    </div>
                {/if}
            {:else if note?.is_secret && note?.is_locked}
                <div class="flex flex-col items-center gap-3 py-12 text-muted-foreground">
                    <Lock class="h-14 w-14" strokeWidth={1.25} />
                    <p class="text-sm">This note is locked. Unlock it to view the content.</p>
                </div>
            {:else}
                <!-- svelte-ignore a11y-click-events-have-key-events -->
                <!-- svelte-ignore a11y-no-static-element-interactions -->
                <div class="prose prose-sm note-prose min-h-[120px] max-w-none break-words" on:click={handleViewClick}>
                    {#if body}
                        {@html sanitizeHtml(body)}
                    {:else}
                        <p class="italic text-muted-foreground">Empty note</p>
                    {/if}
                </div>
                {#key currentNoteId}
                    <AttachmentList attachments={noteAttachments} />
                {/key}
            {/if}

            {#if error}
                <FormMessage>{error}</FormMessage>
            {/if}
        </div>

        <div class="flex justify-end gap-2 border-t p-3">
            {#if editMode}
                <Button
                    variant="outline"
                    on:click={() => {
                        if (!note) return close();
                        editMode = false;
                        error = "";
                    }}>Cancel</Button
                >
                <Button on:click={save} disabled={saving || (!note && isSecret && (!hasVault || !credential)) || (secretStateChanged && !credential)}>
                    {#if saving}<Spinner class="mr-2" />{/if}
                    {note ? "Save changes" : "Create note"}
                </Button>
            {:else}
                <Button variant="outline" on:click={close}>Close</Button>
            {/if}
        </div>
    </Dialog.Content>
</Dialog.Root>
