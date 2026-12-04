<script lang="ts">
    import FileText from "@lucide/svelte/icons/file-text";
    import SearchX from "@lucide/svelte/icons/search-x";
    import { toast } from "svelte-sonner";
    import AppShell from "$lib/components/app/AppShell.svelte";
    import FormMessage from "$lib/components/app/FormMessage.svelte";
    import Spinner from "$lib/components/app/Spinner.svelte";
    import DeleteNoteDialog from "$lib/components/DeleteNoteDialog.svelte";
    import NoteGrid from "$lib/components/NoteGrid.svelte";
    import NoteModal from "$lib/components/NoteModal.svelte";
    import UnlockModal from "$lib/components/UnlockModal.svelte";
    import type { Note } from "$lib/api/client";
    import { filterNotes } from "$lib/notes/filter";
    import { notesStore } from "$lib/stores/notes";
    import { newNoteRequested, noteFilter, searchQuery } from "$lib/stores/view";

    let noteModalOpen = $state(false);
    let editingNote: Note | null = $state(null);
    let unlockModalOpen = $state(false);
    let lockingNote: Note | null = $state(null);
    let deletingNote: Note | null = $state(null);

    $effect(() => {
        if ($newNoteRequested) {
            newNoteRequested.set(false);
            editingNote = null;
            noteModalOpen = true;
        }
    });

    function openNote(note: Note) {
        if (note.is_secret && note.is_locked) {
            noteModalOpen = false; // reached by following a reference
            lockingNote = note;
            unlockModalOpen = true;
        } else {
            editingNote = note;
            noteModalOpen = true;
        }
    }

    function handleUnlocked(note: Note) {
        unlockModalOpen = false;
        editingNote = note;
        noteModalOpen = true;
    }

    function askDelete(id: string) {
        deletingNote = $notesStore.find((n) => n.id === id) ?? null;
    }

    async function togglePin(id: string) {
        const note = $notesStore.find((n) => n.id === id);
        if (!note) return;
        try {
            await notesStore.update(id, { is_pinned: !note.is_pinned });
        } catch (e: unknown) {
            toast.error(e instanceof Error ? e.message : "Failed to update note");
        }
    }

    let filtered = $derived(filterNotes($notesStore, $noteFilter, $searchQuery));
    let pinned = $derived(filtered.filter((n) => n.is_pinned));
    let others = $derived(filtered.filter((n) => !n.is_pinned));
    let narrowed = $derived($searchQuery.trim() !== "" || $noteFilter.kind !== "all");

    const heading = "mb-3 text-xs font-semibold uppercase tracking-wider text-muted-foreground";
</script>

<svelte:head>
    <title>keepcrumb</title>
</svelte:head>

<AppShell>
    {#snippet children({ loading, error })}
        {#if loading}
            <div class="flex justify-center py-20"><Spinner class="h-8 w-8 text-primary" /></div>
        {:else if error}
            <FormMessage>{error}</FormMessage>
        {:else if filtered.length === 0}
            <div class="flex flex-col items-center gap-3 py-24 text-center text-muted-foreground">
                {#if narrowed}
                    <SearchX class="h-12 w-12" strokeWidth={1.25} />
                    <p class="text-lg">No notes match your filter</p>
                {:else}
                    <FileText class="h-12 w-12" strokeWidth={1.25} />
                    <p class="text-lg font-medium text-foreground">No notes yet</p>
                    <p class="text-sm">Create your first note with “New note”.</p>
                {/if}
            </div>
        {:else}
            {#if pinned.length}
                <section class="mb-6">
                    <h2 class={heading}>Pinned</h2>
                    <NoteGrid notes={pinned} onopen={openNote} ondelete={askDelete} ontogglepin={togglePin} />
                </section>
            {/if}
            {#if others.length}
                <section>
                    {#if pinned.length}<h2 class={heading}>Other notes</h2>{/if}
                    <NoteGrid notes={others} onopen={openNote} ondelete={askDelete} ontogglepin={togglePin} />
                </section>
            {/if}
        {/if}
    {/snippet}
</AppShell>

<NoteModal
    open={noteModalOpen}
    note={editingNote}
    onclose={() => (noteModalOpen = false)}
    onopenNote={openNote}
/>
<UnlockModal open={unlockModalOpen} note={lockingNote} onunlocked={handleUnlocked} onclose={() => (unlockModalOpen = false)} />
<DeleteNoteDialog note={deletingNote} onclose={() => (deletingNote = null)} />
