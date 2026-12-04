<script lang="ts">
    import Paperclip from "lucide-svelte/icons/paperclip";
    import { createEventDispatcher } from "svelte";
    import { toast } from "svelte-sonner";
    import type { Note } from "$lib/api/client";
    import { notesStore } from "$lib/stores/notes";
    import ConfirmDialog from "./app/ConfirmDialog.svelte";

    export let note: Note | null = null;

    const dispatch = createEventDispatcher<{ close: void }>();
    let busy = false;
    let error = "";

    $: if (!note) error = "";

    async function remove() {
        if (!note) return;
        busy = true;
        error = "";
        try {
            await notesStore.delete(note.id);
            toast.success("Note deleted");
            dispatch("close");
        } catch (e: unknown) {
            error = e instanceof Error ? e.message : "Failed to delete note";
        } finally {
            busy = false;
        }
    }
</script>

<ConfirmDialog open={note !== null} title="Delete note?" description={`“${note?.title || "Untitled"}” will be permanently deleted. This cannot be undone.`} confirmLabel="Delete note" {busy} {error} on:confirm={remove} on:cancel={() => dispatch("close")}>
    {#if note && note.attachment_count > 0}
        <p class="flex items-center gap-2 text-sm">
            <Paperclip class="h-4 w-4 shrink-0" />
            {note.attachment_count} attachment{note.attachment_count > 1 ? "s" : ""} will also be deleted.
        </p>
    {/if}
</ConfirmDialog>
