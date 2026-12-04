<script lang="ts">
    import type { Note } from "$lib/api/client";
    import NoteCard from "./NoteCard.svelte";

    interface Props {
        onopen: (note: Note) => void;
        ondelete: (id: string) => void;
        ontogglepin: (id: string) => void;
        notes: Note[];
    }

    let { notes, onopen, ondelete, ontogglepin }: Props = $props();
</script>

<div class="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
    {#each notes as note (note.id)}
        <NoteCard {note} {onopen} {ondelete} {ontogglepin} />
    {/each}
</div>
