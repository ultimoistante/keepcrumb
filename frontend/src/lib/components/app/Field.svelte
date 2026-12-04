<script lang="ts">
    import type { HTMLInputAttributes } from "svelte/elements";
    import { Input } from "$lib/components/ui/input";
    import { Label } from "$lib/components/ui/label";

    type $$Props = HTMLInputAttributes & { id: string; label: string; value?: string; hint?: string };

    export let id: string;
    export let label: string;
    export let value = "";
    export let hint = "";
</script>

<div class="grid gap-2">
    <Label for={id}>{label}</Label>
    <Input {id} bind:value aria-describedby={hint ? `${id}-hint` : undefined} {...$$restProps} />
    {#if hint}<p id={`${id}-hint`} class="text-xs text-muted-foreground">{hint}</p>{/if}
</div>
