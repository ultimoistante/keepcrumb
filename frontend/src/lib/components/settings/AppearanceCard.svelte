<script lang="ts">
    import Check from "@lucide/svelte/icons/check";
    import Monitor from "@lucide/svelte/icons/monitor";
    import Moon from "@lucide/svelte/icons/moon";
    import Sun from "@lucide/svelte/icons/sun";
    import * as Card from "$lib/components/ui/card";
    import { PALETTES, palette } from "$lib/stores/palette";
    import { resolvedTheme, theme } from "$lib/stores/theme";
    import { cn } from "$lib/utils";
    import Segmented from "../app/Segmented.svelte";

    const modes = [
        { value: "light" as const, label: "Light", icon: Sun },
        { value: "dark" as const, label: "Dark", icon: Moon },
        { value: "system" as const, label: "System", icon: Monitor }
    ];
</script>

<Card.Root>
    <Card.Header>
        <Card.Title role="heading" aria-level={2} class="text-lg font-semibold">Appearance</Card.Title>
        <Card.Description>Saved in this browser.</Card.Description>
    </Card.Header>
    <Card.Content class="grid gap-5">
        <div class="grid gap-2">
            <span class="text-sm font-medium">Mode</span>
            <div><Segmented label="Mode" value={$theme} options={modes} onChange={(v) => theme.set(v)} /></div>
            {#if $theme === "system"}
                <p class="text-xs text-muted-foreground">Following your system, currently {$resolvedTheme}.</p>
            {/if}
        </div>

        <div class="grid gap-2">
            <span class="text-sm font-medium">Palette</span>
            <div class="grid gap-3 sm:grid-cols-3" role="radiogroup" aria-label="Palette">
                {#each PALETTES as option (option.id)}
                    <button type="button" role="radio" aria-checked={$palette === option.id} class={cn("grid gap-2 rounded-lg border p-3 text-left transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring", $palette === option.id && "border-primary ring-1 ring-primary")} onclick={() => palette.set(option.id)}>
                        <!-- The preview carries its own palette attribute, so it shows that palette's tokens. -->
                        <span class={cn("flex items-center gap-1.5 rounded-md border border-border bg-background p-2", $resolvedTheme === "dark" && "dark")} data-palette={option.id} aria-hidden="true">
                            <span class="h-5 w-5 rounded-full bg-primary"></span>
                            <span class="h-5 w-5 rounded-full border border-border bg-card"></span>
                            <span class="h-5 w-5 rounded-full bg-muted"></span>
                            <span class="h-5 w-5 rounded-full bg-foreground"></span>
                        </span>
                        <span class="flex items-center justify-between text-sm font-medium">{option.label}{#if $palette === option.id}<Check class="h-4 w-4 text-primary" />{/if}</span>
                        <span class="text-xs text-muted-foreground">{option.description}</span>
                    </button>
                {/each}
            </div>
        </div>
    </Card.Content>
</Card.Root>
