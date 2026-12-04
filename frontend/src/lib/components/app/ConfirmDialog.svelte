<script lang="ts">
    import * as AlertDialog from "$lib/components/ui/alert-dialog";
    import { Button } from "$lib/components/ui/button";
    import Spinner from "./Spinner.svelte";

    interface Props {
        onconfirm: () => void;
        oncancel: () => void;
        open?: boolean;
        title: string;
        description?: string;
        confirmLabel?: string;
        busy?: boolean;
        error?: string;
        children?: import('svelte').Snippet;
    }

    let {
        open = false,
        title,
        description = "",
        confirmLabel = "Delete",
        busy = false,
        error = "",
        children, onconfirm, oncancel }: Props = $props();


    function onOpenChange(next: boolean) {
        if (!next && !busy) oncancel();
    }
</script>

<AlertDialog.Root {open} {onOpenChange}>
    <AlertDialog.Content class="max-h-[90vh] overflow-y-auto data-[size=default]:max-w-[calc(100%-2rem)] data-[size=default]:sm:max-w-md">
        <AlertDialog.Header>
            <AlertDialog.Title>{title}</AlertDialog.Title>
            {#if description}
                <AlertDialog.Description>{description}</AlertDialog.Description>
            {/if}
        </AlertDialog.Header>
        {@render children?.()}
        {#if error}
            <p class="text-sm text-destructive" role="alert">{error}</p>
        {/if}
        <AlertDialog.Footer class="gap-2">
            <Button variant="outline" disabled={busy} onclick={oncancel}>Cancel</Button>
            <Button variant="destructive" disabled={busy} onclick={onconfirm}>
                {#if busy}<Spinner class="mr-2" />{/if}
                {confirmLabel}
            </Button>
        </AlertDialog.Footer>
    </AlertDialog.Content>
</AlertDialog.Root>
