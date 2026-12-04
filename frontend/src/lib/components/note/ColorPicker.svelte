<script lang="ts">
    import Check from "@lucide/svelte/icons/check";
    import { noteColor } from "$lib/notes/color";
    import { cn } from "$lib/utils";

    interface Props {
        value?: string;
    }

    let { value = $bindable("") }: Props = $props();

    const COLORS = [
        { value: "", label: "Default" },
        { value: "yellow", label: "Yellow" },
        { value: "blue", label: "Blue" },
        { value: "green", label: "Green" },
        { value: "pink", label: "Pink" },
        { value: "purple", label: "Purple" }
    ];
</script>

<div class="flex flex-wrap items-center gap-2" role="radiogroup" aria-label="Note colour">
    {#each COLORS as color}
        <button type="button" role="radio" aria-checked={value === color.value} aria-label={color.label} title={color.label} class={cn("grid h-7 w-7 place-items-center rounded-full border border-input focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring", value === color.value && "ring-2 ring-ring ring-offset-2 ring-offset-background")} style={color.value ? `background:${noteColor(color.value)}` : ""} onclick={() => (value = color.value)}>
            {#if value === color.value}<Check class={cn("h-4 w-4", color.value && "text-black")} />{/if}
        </button>
    {/each}
</div>
