<script lang="ts">
    import Smile from "lucide-svelte/icons/smile";
    import { createEventDispatcher } from "svelte";
    import { Button } from "$lib/components/ui/button";
    import * as Dialog from "$lib/components/ui/dialog";
    import { Input } from "$lib/components/ui/input";
    import { Label } from "$lib/components/ui/label";
    import type { Tag } from "$lib/api/client";
    import { EMOJIS } from "$lib/notes/emojis";
    import { notesStore } from "$lib/stores/notes";
    import { tagsStore } from "$lib/stores/tags";
    import Spinner from "./Spinner.svelte";

    export let tag: Tag | null = null;

    const dispatch = createEventDispatcher<{ close: void }>();

    let name = "";
    let emoji = "";
    let error = "";
    let saving = false;
    let loadedId = "";

    $: if (tag && tag.id !== loadedId) {
        loadedId = tag.id;
        name = tag.name;
        emoji = tag.emoji;
        error = "";
    } else if (!tag) {
        loadedId = "";
    }

    async function save() {
        if (!tag) return;
        if (!name.trim()) {
            error = "Name cannot be empty.";
            return;
        }
        saving = true;
        error = "";
        try {
            const updated = await tagsStore.updateTag(tag.id, { name: name.trim(), emoji: emoji.trim() });
            notesStore.patchTagInNotes(updated);
            dispatch("close");
        } catch (e: unknown) {
            error = e instanceof Error ? e.message : "Failed to rename tag";
        } finally {
            saving = false;
        }
    }
</script>

<Dialog.Root open={tag !== null} onOpenChange={(next) => !next && dispatch("close")}>
    <Dialog.Content class="max-h-[90vh] w-[calc(100%-2rem)] max-w-sm overflow-y-auto rounded-lg">
        <Dialog.Header>
            <Dialog.Title>Edit tag</Dialog.Title>
        </Dialog.Header>
        <form class="grid gap-4" on:submit|preventDefault={save}>
            <div class="grid gap-2">
                <Label for="tag-name">Name</Label>
                <div class="flex items-center gap-2">
                    <span class="grid h-10 w-10 shrink-0 place-items-center rounded-md border border-input text-lg">
                        {#if emoji}{emoji}{:else}<Smile class="h-4 w-4 text-muted-foreground" />{/if}
                    </span>
                    <Input id="tag-name" bind:value={name} autocomplete="off" />
                </div>
            </div>
            <div class="grid max-h-36 grid-cols-8 gap-1 overflow-y-auto rounded-md border p-2">
                {#each EMOJIS as item}
                    <button type="button" class="rounded p-1 text-lg leading-none hover:bg-accent" class:bg-accent={emoji === item} on:click={() => (emoji = item)}>{item}</button>
                {/each}
            </div>
            {#if error}<p class="text-sm text-destructive" role="alert">{error}</p>{/if}
            <Dialog.Footer class="gap-2">
                {#if emoji}
                    <Button type="button" variant="ghost" class="sm:mr-auto" on:click={() => (emoji = "")}>Clear emoji</Button>
                {/if}
                <Button type="button" variant="outline" on:click={() => dispatch("close")}>Cancel</Button>
                <Button type="submit" disabled={saving}>
                    {#if saving}<Spinner class="mr-2" />{/if}Save
                </Button>
            </Dialog.Footer>
        </form>
    </Dialog.Content>
</Dialog.Root>
