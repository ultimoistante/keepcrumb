<script lang="ts">
    import Ban from "@lucide/svelte/icons/ban";
    import Check from "@lucide/svelte/icons/check";
    import Palette from "@lucide/svelte/icons/palette";
    import { Popover } from "bits-ui";
    import { buttonVariants } from "$lib/components/ui/button";
    import { BACKGROUNDS, COLORS, appearanceClass, appearanceStyle } from "$lib/notes/appearance";
    import { cn } from "$lib/utils";

    interface Props {
        color: string;
        background: string;
        onchange: (patch: { color?: string; background?: string }) => void;
        class?: string;
    }

    let { color, background, onchange, class: className = "" }: Props = $props();

    const swatch = "relative grid size-9 place-items-center rounded-full border border-input focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";
    const chosen = "ring-2 ring-primary ring-offset-2 ring-offset-popover";
</script>

<Popover.Root>
    <Popover.Trigger class={cn(buttonVariants({ variant: "ghost", size: "icon" }), "h-8 w-8", className)} aria-label="Colour and background" title="Colour and background">
        <Palette class="h-4 w-4" />
    </Popover.Trigger>
    <Popover.Portal>
        <Popover.Content class="z-50 grid w-[min(19rem,calc(100vw-1rem))] gap-3 rounded-lg border bg-popover p-3 text-popover-foreground shadow-md" sideOffset={6} collisionPadding={8}>
            <div class="grid grid-cols-6 justify-items-center gap-2" role="radiogroup" aria-label="Note colour">
                {#each COLORS as option (option.value)}
                    <button type="button" role="radio" aria-checked={color === option.value} aria-label={option.label} title={option.label} class={cn(swatch, appearanceClass(option.value, ""), color === option.value && chosen)} style={appearanceStyle(option.value, "")} onclick={() => onchange({ color: option.value })}>
                        {#if color === option.value}<Check class="h-4 w-4" />{:else if !option.value}<Ban class="h-4 w-4 text-muted-foreground" />{/if}
                    </button>
                {/each}
            </div>
            <div class="grid grid-cols-5 justify-items-center gap-2 border-t pt-3" role="radiogroup" aria-label="Note background">
                {#each BACKGROUNDS as option (option.value)}
                    <button type="button" role="radio" aria-checked={background === option.value} aria-label={option.label} title={option.label} class={cn(swatch, "size-11 overflow-hidden", appearanceClass(color, option.value), "[&.note-patterned::before]:opacity-30", background === option.value && chosen)} style={appearanceStyle(color, option.value, true)} onclick={() => onchange({ background: option.value })}>
                        {#if background === option.value}<Check class="h-4 w-4" />{:else if !option.value}<Ban class="h-4 w-4 text-muted-foreground" />{/if}
                    </button>
                {/each}
            </div>
        </Popover.Content>
    </Popover.Portal>
</Popover.Root>
