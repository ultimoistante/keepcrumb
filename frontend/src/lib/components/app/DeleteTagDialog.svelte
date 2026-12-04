<script lang="ts">
    import Lock from "@lucide/svelte/icons/lock";
    import type { Tag } from "$lib/api/client";
    import { notesStore } from "$lib/stores/notes";
    import { tagsStore } from "$lib/stores/tags";
    import { noteFilter } from "$lib/stores/view";
    import ConfirmDialog from "./ConfirmDialog.svelte";

    interface Props {
        onclose: () => void;
        tag?: Tag | null;
    }

    let { tag = null, onclose }: Props = $props();

    let busy = $state(false);
    let error = $state("");

    $effect(() => {
        if (!tag) error = "";
    });
    let affected = $derived(tag ? $notesStore.filter((n) => n.tags?.some((t) => t.id === tag!.id)) : []);
    let description = $derived(affected.length ? `This tag will be removed from ${affected.length} note${affected.length > 1 ? "s" : ""}. The notes themselves are not deleted.` : "No notes are currently tagged with this tag.");

    async function remove() {
        if (!tag) return;
        const id = tag.id;
        busy = true;
        error = "";
        try {
            await tagsStore.remove(id);
            notesStore.removeTagFromNotes(id);
            if ($noteFilter.kind === "tag" && $noteFilter.id === id) noteFilter.set({ kind: "all" });
            onclose();
        } catch (e: unknown) {
            error = e instanceof Error ? e.message : "Failed to delete tag";
        } finally {
            busy = false;
        }
    }
</script>

<ConfirmDialog open={tag !== null} title={`Delete tag "${tag?.name ?? ""}"?`} {description} confirmLabel="Delete tag" {busy} {error} onconfirm={remove} oncancel={onclose}>
    {#if affected.length}
        <ul class="max-h-52 divide-y overflow-y-auto rounded-md border text-sm">
            {#each affected as note (note.id)}
                <li class="flex items-center gap-2 px-3 py-2">
                    {#if note.is_secret}<Lock class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />{/if}
                    <span class="truncate">{note.title || "Untitled"}</span>
                </li>
            {/each}
        </ul>
    {/if}
</ConfirmDialog>
