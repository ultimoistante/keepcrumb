<script lang="ts">
    import Paperclip from "@lucide/svelte/icons/paperclip";
    import { toast } from "svelte-sonner";
    import type { Note } from "$lib/api/client";
    import { notesStore } from "$lib/stores/notes";
    import ConfirmDialog from "./app/ConfirmDialog.svelte";

    interface Props {
        onclose: () => void;
        note?: Note | null;
    }

    let { note = null, onclose }: Props = $props();

    let busy = $state(false);
    let error = $state("");

    $effect(() => {
        if (!note) error = "";
    });

    async function remove() {
        if (!note) return;
        busy = true;
        error = "";
        try {
            await notesStore.delete(note.id);
            toast.success("Note deleted");
            onclose();
        } catch (e: unknown) {
            error = e instanceof Error ? e.message : "Failed to delete note";
        } finally {
            busy = false;
        }
    }
</script>

<ConfirmDialog open={note !== null} title="Delete note?" description={`“${note?.title || "Untitled"}” will be permanently deleted. This cannot be undone.`} confirmLabel="Delete note" {busy} {error} onconfirm={remove} oncancel={onclose}>
    {#if note && note.attachment_count > 0}
        <p class="flex items-center gap-2 text-sm">
            <Paperclip class="h-4 w-4 shrink-0" />
            {note.attachment_count} attachment{note.attachment_count > 1 ? "s" : ""} will also be deleted.
        </p>
    {/if}
</ConfirmDialog>
