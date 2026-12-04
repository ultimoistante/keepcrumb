<script lang="ts">
    import Lock from "lucide-svelte/icons/lock";
    import { createEventDispatcher } from "svelte";
    import { Button } from "$lib/components/ui/button";
    import * as Dialog from "$lib/components/ui/dialog";
    import { Input } from "$lib/components/ui/input";
    import { notes as notesApi, type Note } from "$lib/api/client";
    import FormMessage from "./app/FormMessage.svelte";
    import Spinner from "./app/Spinner.svelte";

    export let note: Note | null = null;
    export let open: boolean = false;

    const dispatch = createEventDispatcher<{ unlocked: Note; close: void }>();

    let credential = "";
    let loading = false;
    let error = "";

    $: if (open) {
        credential = "";
        error = "";
    }

    async function unlock() {
        if (!note || !credential) return;
        error = "";
        loading = true;
        try {
            const unlocked = await notesApi.unlock(note.id, credential);
            // Do NOT update the store — the card stays locked on the home page.
            // The decrypted content is only available inside the modal that opens next.
            dispatch("unlocked", unlocked);
        } catch (e: unknown) {
            error = e instanceof Error ? e.message : "Invalid credential";
        } finally {
            loading = false;
        }
    }
</script>

<Dialog.Root open={open && note !== null} onOpenChange={(next) => !next && open && dispatch("close")}>
    <Dialog.Content class="w-[calc(100%-2rem)] max-w-sm rounded-lg">
        <Dialog.Header class="items-center text-center sm:text-center">
            <span class="grid h-12 w-12 place-items-center rounded-full bg-primary/10 text-primary"><Lock class="h-6 w-6" /></span>
            <Dialog.Title>Unlock secret note</Dialog.Title>
            <Dialog.Description class="break-words">Enter your vault PIN or vault password to decrypt “{note?.title || "Untitled"}”.</Dialog.Description>
        </Dialog.Header>
        <form class="grid gap-3" on:submit|preventDefault={unlock}>
            <Input type="password" placeholder="Vault PIN or password" aria-label="Vault PIN or password" bind:value={credential} autocomplete="off" />
            {#if error}<FormMessage>{error}</FormMessage>{/if}
            <div class="grid grid-cols-2 gap-2">
                <Button type="button" variant="outline" on:click={() => dispatch("close")}>Cancel</Button>
                <Button type="submit" disabled={loading || !credential}>
                    {#if loading}<Spinner class="mr-2" />{/if}Unlock
                </Button>
            </div>
        </form>
    </Dialog.Content>
</Dialog.Root>
