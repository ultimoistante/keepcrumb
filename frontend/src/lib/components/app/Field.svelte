<script lang="ts">
    import type { HTMLInputAttributes, HTMLInputTypeAttribute } from "svelte/elements";
    import { Input } from "$lib/components/ui/input";
    import { Label } from "$lib/components/ui/label";

    type Props = Omit<HTMLInputAttributes, "type" | "files" | "value" | "id"> & {
        id: string;
        label: string;
        value?: string;
        hint?: string;
        type?: Exclude<HTMLInputTypeAttribute, "file">;
    };

    let { id, label, value = $bindable(""), hint = "", type = "text", ...rest }: Props = $props();
</script>

<div class="grid gap-2">
    <Label for={id}>{label}</Label>
    <Input {id} {type} bind:value aria-describedby={hint ? `${id}-hint` : undefined} {...rest} />
    {#if hint}<p id={`${id}-hint`} class="text-xs text-muted-foreground">{hint}</p>{/if}
</div>
