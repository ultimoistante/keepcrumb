<script lang="ts">
    import Pencil from "@lucide/svelte/icons/pencil";
    import Trash2 from "@lucide/svelte/icons/trash-2";
    import { Button } from "$lib/components/ui/button";

    interface Props {
        onedit: () => void;
        ondelete: () => void;
        username: string;
        isSelf?: boolean;
    }

    let { username, isSelf = false, onedit, ondelete }: Props = $props();

</script>

<div class="flex shrink-0 justify-end gap-1">
    <Button variant="ghost" size="icon" class="h-8 w-8" title="Edit" aria-label={`Edit ${username}`} onclick={onedit}>
        <Pencil class="h-4 w-4" />
    </Button>
    <Button variant="ghost" size="icon" class="h-8 w-8 hover:text-destructive" title="Delete" aria-label={`Delete ${username}`} disabled={isSelf} onclick={ondelete}>
        <Trash2 class="h-4 w-4" />
    </Button>
</div>
