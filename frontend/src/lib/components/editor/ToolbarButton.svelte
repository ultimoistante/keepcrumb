<script lang="ts">
    import { cn } from "$lib/utils";

    interface Props {
        onclick: () => void;
        label: string;
        active?: boolean;
        disabled?: boolean;
        class?: string;
        children?: import('svelte').Snippet;
    }

    let {
        label,
        active = false,
        disabled = false,
        class: className = "",
        children, onclick }: Props = $props();
    
</script>

<button type="button" title={label} aria-label={label} aria-pressed={active} {disabled} class={cn("inline-flex h-8 min-w-8 shrink-0 items-center justify-center gap-1.5 rounded-md px-1.5 text-xs transition-colors hover:bg-accent hover:text-accent-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-40", active && "bg-accent text-primary", className)} {onclick}>
    {@render children?.()}
</button>
