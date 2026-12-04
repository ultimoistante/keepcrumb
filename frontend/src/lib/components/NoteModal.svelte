<script lang="ts">
    import { cn } from "$lib/utils";
    import { fullscreenOnNarrow } from "./app/fullscreen";
    import { tick, untrack } from "svelte";
    import { renderTasks, toggleTask } from "$lib/notes/checklist";
    import { sanitizeHtml } from "$lib/sanitize";
    import Lock from "@lucide/svelte/icons/lock";
    import Pencil from "@lucide/svelte/icons/pencil";
    import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
    import { Button } from "$lib/components/ui/button";
    import * as Dialog from "$lib/components/ui/dialog";
    import { Input } from "$lib/components/ui/input";
    import { Label } from "$lib/components/ui/label";
    import { Switch } from "$lib/components/ui/switch";
    import FormMessage from "./app/FormMessage.svelte";
    import Spinner from "./app/Spinner.svelte";
    import AttachmentList from "./note/AttachmentList.svelte";
    import AppearancePicker from "./note/AppearancePicker.svelte";
    import { appearanceClass, appearanceStyle } from "$lib/notes/appearance";
    import { toast } from "svelte-sonner";
    import TagPicker from "./note/TagPicker.svelte";
    import { notesStore } from "$lib/stores/notes";
    import { currentUser } from "$lib/stores/auth";
    import { tagsStore } from "$lib/stores/tags";
    import RichEditor from "./RichEditor.svelte";
    import { attachments as attachmentsApi, type Attachment, type Note, type Tag } from "$lib/api/client";

    interface Props {
        onclose: () => void;
        onopenNote: (note: Note) => void;
        note?: Note | null; // null = create mode
        open?: boolean;
    }

    let { note = null, open = false, onclose, onopenNote }: Props = $props();


    // Form state
    let title = $state("");
    let body = $state("");
    let isSecret = $state(false);
    let color = $state("");
    let background = $state("");
    let credential = $state("");
    let saving = $state(false);
    let error = $state("");

    // Tags
    let noteTags: Tag[] = $state([]);

    // Attachments
    let noteAttachments: Attachment[] = $state([]);
    let currentNoteId: string | null = $state(null);

    // View vs edit mode (only relevant for existing notes)
    let editMode = $state(false);

    /** The note as last saved: what the form returns to. `note` is not refreshed while open. */
    let saved: Pick<Note, "title" | "is_secret" | "color" | "background" | "tags"> & { body: string };

    function fill() {
        title = saved.title;
        body = saved.body;
        isSecret = saved.is_secret;
        color = saved.color;
        background = saved.background;
        noteTags = [...(saved.tags ?? [])];
        credential = "";
        error = "";
    }

    // Fill the form when the window opens or shows another note (a followed
    // reference). Guarded by the note id, so that other updates of `note` never
    // reset what the user is editing.
    let shown: string | null = null; // plain: it only guards the effect below
    $effect.pre(() => {
        const next = open ? (note?.id ?? "new") : null;
        if (next !== shown) {
            shown = next;
            if (next) untrack(() => {
                saved = note
                    ? { title: note.title, body: note.body ?? "", is_secret: note.is_secret, color: note.color, background: note.background, tags: note.tags }
                    : { title: "", body: "", is_secret: false, color: "", background: "", tags: [] };
                fill();
                editMode = !note; // existing notes open in view mode
                currentNoteId = note?.id ?? null;
                noteAttachments = [];
                if (note) {
                    attachmentsApi
                        .list(note.id)
                        .then((a) => (noteAttachments = a))
                        .catch(() => {});
                }
            });
        }
    });

    // Ticking while reading. Saving a secret note needs the vault password, so
    // its boxes can only be changed while editing.
    let canTick = $derived(!!note && !note.is_secret);
    let showDone = $state(true);
    let reading = $state<HTMLElement>();
    let saves: Promise<unknown> = Promise.resolve();

    async function handleTick(event: Event) {
        const box = event.target as HTMLInputElement;
        const index = box.closest("li[data-task]")?.getAttribute("data-task");
        if (!note || !canTick || index == null) return;
        const id = note.id;
        const next = toggleTask(body, Number(index));
        body = next;
        // One at a time, so that quick ticks reach the server in order.
        saves = saves.then(async () => {
            try {
                await notesStore.update(id, { body: next });
                if (shown === id) saved.body = next;
            } catch (e) {
                if (shown === id) body = saved.body;
                toast.error(e instanceof Error ? e.message : "Failed to save the list");
            }
        });
        // The list is redrawn: keep the keyboard where it was.
        await tick();
        reading?.querySelector<HTMLElement>(`li[data-task="${index}"] > label > input`)?.focus();
    }

    /** While reading, a new colour or background is saved at once; while editing, with the note. */
    async function restyle(patch: { color?: string; background?: string }) {
        const before = { color, background };
        color = patch.color ?? color;
        background = patch.background ?? background;
        if (editMode || !note) return;
        try {
            await notesStore.update(note.id, patch);
            saved = { ...saved, color, background };
        } catch (e) {
            ({ color, background } = before);
            toast.error(e instanceof Error ? e.message : "Failed to update note");
        }
    }

    let hasVault = $derived($currentUser?.has_vault ?? false);

    // Whether user is toggling the secret state compared to original
    let secretStateChanged = $derived(note ? isSecret !== note.is_secret : false);

    async function save() {
        error = "";
        saving = true;
        try {
            if (note) {
                // Update existing note
                const payload: Record<string, unknown> = { title, body, color, background, tags: noteTags.map((t) => t.id) };
                if (secretStateChanged) {
                    if (!credential) {
                        error = "Enter your vault password to change the secret state.";
                        saving = false;
                        return;
                    }
                    payload.is_secret = isSecret;
                    payload.credential = credential;
                } else if (note.is_secret && credential) {
                    payload.credential = credential;
                }
                await notesStore.update(note.id, payload);
                onclose();
            } else if (currentNoteId) {
                // Auto-save already created the note (e.g. a file was attached before
                // the user clicked Save). Update it with the final title, body, tags
                // and colour instead of creating a duplicate.
                if (isSecret && !credential) {
                    error = "Please enter your vault password to create a secret note.";
                    return;
                }
                const payload: Record<string, unknown> = {
                    title: title || "Untitled",
                    body,
                    color,
                    background,
                    tags: noteTags.map((t) => t.id),
                };
                if (isSecret) {
                    payload.is_secret = true;
                    payload.credential = credential;
                }
                await notesStore.update(currentNoteId, payload);
                onclose();
            } else {
                // Create new note
                if (isSecret && !credential) {
                    error = "Please enter your vault password to create a secret note.";
                    return;
                }
                const created = await notesStore.create({
                    title,
                    body,
                    is_secret: isSecret,
                    color,
                    background,
                    tags: noteTags.map((t) => t.id),
                    ...(isSecret ? { credential } : {}),
                });
                // Expose the new note's id so pending file uploads can proceed
                currentNoteId = created.id;
                onclose();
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
                background,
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
        const summary = target.closest("details.done-items > summary");
        if (summary) {
            // Remembered here, because ticking redraws the list.
            event.preventDefault();
            showDone = !showDone;
            return;
        }
        const anchor = target.closest("a") as HTMLAnchorElement | null;
        if (!anchor) return;
        const href = anchor.getAttribute("href") ?? "";
        if (href.startsWith("#note-")) {
            event.preventDefault();
            const targetId = href.slice(6); // strip "#note-"
            const targetNote = $notesStore.find((n) => n.id === targetId);
            if (targetNote) onopenNote(targetNote);
        }
    }

    function close() {
        onclose();
    }
</script>

<Dialog.Root {open} onOpenChange={(next) => !next && close()}>
    <Dialog.Content class={cn("flex max-h-[94vh] max-w-[calc(100%-1rem)] flex-col gap-0 overflow-hidden p-0 sm:max-w-3xl", fullscreenOnNarrow, appearanceClass(color, background))} style={appearanceStyle(color, background)} interactOutsideBehavior={editMode ? "ignore" : "close"}>
        <div class="flex items-center gap-2 border-b py-3 pl-4 pr-12">
            {#if editMode}
                <Dialog.Title class="sr-only">{note ? "Edit note" : "New note"}</Dialog.Title>
                <Input type="text" placeholder="Note title" aria-label="Note title" class="text-lg font-semibold" bind:value={title} />
            {:else}
                <Dialog.Title class="line-clamp-2 min-w-0 flex-1 break-words py-1.5 text-xl leading-snug">{title || "Untitled"}</Dialog.Title>
                {#if note}
                    <Button variant="ghost" size="icon" class="h-8 w-8 shrink-0" title="Edit note" aria-label="Edit note" onclick={() => (editMode = true)}>
                        <Pencil class="h-4 w-4" />
                    </Button>
                {/if}
            {/if}
        </div>

        <div class="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4">
            {#if editMode}
                <div class="shrink-0 overflow-hidden rounded-md border border-input">
                    <RichEditor content={body} editable={true} placeholder="Write something…" noteId={currentNoteId} allNotes={$notesStore} attachments={noteAttachments} onchange={(html) => (body = html)} onautoSave={handleAutoSave} onattachmentAdded={handleAttachmentAdded} onattachmentDeleted={handleAttachmentDeleted} />
                </div>

                <div class="grid gap-2">
                    <span class="text-sm font-medium">Tags</span>
                    <TagPicker bind:selected={noteTags} onerror={(message) => (error = message)} />
                </div>

                {#if !hasVault}
                    <FormMessage tone="warning">
                        <span class="flex items-start gap-2">
                            <TriangleAlert class="mt-0.5 h-4 w-4 shrink-0" />
                            <span>To create secret notes, first set a vault password in <strong>Settings</strong>.</span>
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
                                        {isSecret ? "Enter your vault password to encrypt this note" : "Enter your vault password to decrypt and un-secret this note"}
                                    {:else}
                                        Vault password (required to save changes to a secret note)
                                    {/if}
                                </Label>
                                <Input id="cred-input" type="password" placeholder="Vault password" bind:value={credential} autocomplete="off" />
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
                <!-- svelte-ignore a11y_click_events_have_key_events -->
                <!-- svelte-ignore a11y_no_static_element_interactions -->
                <div bind:this={reading} class="prose prose-sm note-prose min-h-[120px] max-w-none break-words" onclick={handleViewClick} onchange={handleTick}>
                    {#if body}
                        {@html renderTasks(sanitizeHtml(body), { interactive: canTick, expanded: showDone })}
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
            <AppearancePicker {color} {background} onchange={restyle} class="mr-auto h-9 w-9" />
            {#if editMode}
                <Button
                    variant="outline"
                    onclick={() => {
                        if (!note) return close();
                        fill();
                        editMode = false;
                    }}>Cancel</Button
                >
                <Button onclick={save} disabled={saving || (!note && isSecret && (!hasVault || !credential)) || (secretStateChanged && !credential)}>
                    {#if saving}<Spinner class="mr-2" />{/if}
                    {note ? "Save changes" : "Create note"}
                </Button>
            {:else}
                <Button variant="outline" onclick={close}>Close</Button>
            {/if}
        </div>
    </Dialog.Content>
</Dialog.Root>
