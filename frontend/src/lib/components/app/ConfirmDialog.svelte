<script lang="ts">
    import { createEventDispatcher } from "svelte";
    import * as AlertDialog from "$lib/components/ui/alert-dialog";
    import { Button } from "$lib/components/ui/button";
    import Spinner from "./Spinner.svelte";

    export let open = false;
    export let title: string;
    export let description = "";
    export let confirmLabel = "Delete";
    export let busy = false;
    export let error = "";

    const dispatch = createEventDispatcher<{ confirm: void; cancel: void }>();

    function onOpenChange(next: boolean) {
        if (!next && !busy) dispatch("cancel");
    }
</script>

<AlertDialog.Root {open} {onOpenChange}>
    <AlertDialog.Content class="max-h-[90vh] w-[calc(100%-2rem)] max-w-md overflow-y-auto rounded-lg">
        <AlertDialog.Header>
            <AlertDialog.Title>{title}</AlertDialog.Title>
            {#if description}
                <AlertDialog.Description>{description}</AlertDialog.Description>
            {/if}
        </AlertDialog.Header>
        <slot />
        {#if error}
            <p class="text-sm text-destructive" role="alert">{error}</p>
        {/if}
        <AlertDialog.Footer class="gap-2">
            <Button variant="outline" disabled={busy} on:click={() => dispatch("cancel")}>Cancel</Button>
            <Button variant="destructive" disabled={busy} on:click={() => dispatch("confirm")}>
                {#if busy}<Spinner class="mr-2" />{/if}
                {confirmLabel}
            </Button>
        </AlertDialog.Footer>
    </AlertDialog.Content>
</AlertDialog.Root>
