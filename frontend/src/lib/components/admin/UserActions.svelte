<script lang="ts">
    import Pencil from "lucide-svelte/icons/pencil";
    import Trash2 from "lucide-svelte/icons/trash-2";
    import { createEventDispatcher } from "svelte";
    import { Button } from "$lib/components/ui/button";

    export let username: string;
    export let isSelf = false;

    const dispatch = createEventDispatcher<{ edit: void; delete: void }>();
</script>

<div class="flex shrink-0 justify-end gap-1">
    <Button variant="ghost" size="icon" class="h-8 w-8" title="Edit" aria-label={`Edit ${username}`} on:click={() => dispatch("edit")}>
        <Pencil class="h-4 w-4" />
    </Button>
    <Button variant="ghost" size="icon" class="h-8 w-8 hover:text-destructive" title="Delete" aria-label={`Delete ${username}`} disabled={isSelf} on:click={() => dispatch("delete")}>
        <Trash2 class="h-4 w-4" />
    </Button>
</div>
