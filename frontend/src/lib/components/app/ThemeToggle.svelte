<script lang="ts">
    import Moon from "@lucide/svelte/icons/moon";
    import Sun from "@lucide/svelte/icons/sun";
    import { Button } from "$lib/components/ui/button";
    import { resolvedTheme, theme } from "$lib/stores/theme";
</script>

<Button variant="outline" size="icon" class="h-9 w-9 shrink-0" title="Toggle theme" aria-label="Toggle theme" onclick={() => theme.toggle()}>
    {#if $resolvedTheme === "dark"}
        <Sun class="h-4 w-4" />
    {:else}
        <Moon class="h-4 w-4" />
    {/if}
</Button>
