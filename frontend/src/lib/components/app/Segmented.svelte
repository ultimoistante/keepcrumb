<script lang="ts" generics="T extends string">
    import type { Component } from "svelte";
    import { cn } from "$lib/utils";

    interface Props {
        value: T;
        options: { value: T; label: string; icon?: Component }[];
        label: string;
        onChange: (value: T) => void;
    }

    let {
        value,
        options,
        label,
        onChange
    }: Props = $props();
</script>

<div class="inline-flex flex-wrap rounded-md bg-muted p-1" role="radiogroup" aria-label={label}>
    {#each options as option (option.value)}
        <button type="button" role="radio" aria-checked={value === option.value} class={cn("inline-flex items-center gap-1.5 rounded-sm px-3 py-1.5 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring", value === option.value ? "bg-card text-foreground shadow-sm" : "text-muted-foreground hover:text-foreground")} onclick={() => onChange(option.value)}>
            {#if option.icon}<option.icon class="h-4 w-4" />{/if}
            {option.label}
        </button>
    {/each}
</div>
