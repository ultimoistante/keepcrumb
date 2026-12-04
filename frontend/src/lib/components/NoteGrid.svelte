<script lang="ts">
    import type { Note } from "$lib/api/client";
    import NoteCard from "./NoteCard.svelte";

    export let notes: Note[];
</script>

<div class="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
    {#each notes as note (note.id)}
        <NoteCard {note} on:open on:delete on:togglePin />
    {/each}
</div>
