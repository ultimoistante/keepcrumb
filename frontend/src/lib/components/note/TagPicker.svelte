<script lang="ts">
    import Plus from "@lucide/svelte/icons/plus";
    import Smile from "@lucide/svelte/icons/smile";
    import X from "@lucide/svelte/icons/x";
    import { Badge } from "$lib/components/ui/badge";
    import { Button } from "$lib/components/ui/button";
    import { Input } from "$lib/components/ui/input";
    import type { Tag } from "$lib/api/client";
    import { EMOJIS } from "$lib/notes/emojis";
    import { tagsStore } from "$lib/stores/tags";

    interface Props {
        onerror: (message: string) => void;
        selected?: Tag[];
    }

    let { selected = $bindable([]), onerror }: Props = $props();


    let input = $state("");
    let emoji = $state("");
    let showEmojis = $state(false);
    let open = $state(false);
    let root: HTMLDivElement;

    let name = $derived(input.trim());
    let suggestions = $derived($tagsStore.filter((t) => !selected.some((s) => s.id === t.id) && t.name.toLowerCase().includes(name.toLowerCase())));
    let canCreate = $derived(name !== "" && !$tagsStore.some((t) => t.name.toLowerCase() === name.toLowerCase()));

    function add(tag: Tag) {
        if (!selected.some((t) => t.id === tag.id)) selected = [...selected, tag];
        input = "";
        open = false;
        showEmojis = false;
    }

    async function create() {
        if (!name) return;
        try {
            add(await tagsStore.create(name, emoji.trim()));
            emoji = "";
        } catch (e: unknown) {
            onerror(e instanceof Error ? e.message : "Failed to create tag");
        }
    }

    function onKeydown(e: KeyboardEvent) {
        if (e.key === "Enter") {
            e.preventDefault();
            if (suggestions.length) add(suggestions[0]);
            else if (canCreate) create();
        } else if (e.key === "Escape" && open) {
            // Close the list only, not the surrounding dialog.
            e.preventDefault();
            e.stopPropagation();
            open = false;
        }
    }

    function onFocusout(e: FocusEvent) {
        if (!root.contains(e.relatedTarget as Node | null)) {
            open = false;
            showEmojis = false;
        }
    }
</script>

<div class="grid gap-2" bind:this={root} onfocusout={onFocusout}>
    <div class="flex flex-wrap items-center gap-1.5">
        {#each selected as tag (tag.id)}
            <Badge variant="secondary" class="h-auto gap-1 py-1 text-sm">
                {tag.emoji ? `${tag.emoji} ` : ""}{tag.name}
                <button type="button" class="rounded-full opacity-70 hover:opacity-100" aria-label={`Remove tag ${tag.name}`} onclick={() => (selected = selected.filter((t) => t.id !== tag.id))}><X class="h-3 w-3" /></button>
            </Badge>
        {/each}
        <Input type="text" class="h-9 w-36" placeholder="Add tag…" aria-label="Add tag" autocomplete="off" bind:value={input} onfocus={() => (open = true)} oninput={() => (open = true)} onkeydown={onKeydown} />
    </div>

    {#if open && (suggestions.length || canCreate)}
        <div class="grid gap-1 rounded-md border bg-popover p-1 text-sm text-popover-foreground shadow-sm">
            {#if suggestions.length}
                <div class="flex max-h-32 flex-wrap gap-1 overflow-y-auto p-1">
                    {#each suggestions as tag (tag.id)}
                        <Button variant="outline" size="sm" class="h-8" onclick={() => add(tag)}>{tag.emoji ? `${tag.emoji} ` : ""}{tag.name}</Button>
                    {/each}
                </div>
            {/if}
            {#if canCreate}
                <div class="flex items-center gap-1">
                    <Button variant="outline" size="icon" class="h-8 w-8 shrink-0 text-base" aria-label="Pick emoji" onclick={() => (showEmojis = !showEmojis)}>
                        {#if emoji}{emoji}{:else}<Smile class="h-4 w-4" />{/if}
                    </Button>
                    <Button variant="ghost" size="sm" class="h-8 min-w-0 flex-1 justify-start" onclick={create}><Plus class="mr-2 h-4 w-4 shrink-0" /><span class="truncate">Create “{name}”</span></Button>
                </div>
                {#if showEmojis}
                    <div class="grid max-h-32 grid-cols-8 gap-1 overflow-y-auto p-1 sm:grid-cols-12">
                        {#each EMOJIS as item}
                            <button type="button" class="rounded p-1 text-lg leading-none hover:bg-accent" onclick={() => { emoji = item; showEmojis = false; }}>{item}</button>
                        {/each}
                    </div>
                {/if}
            {/if}
        </div>
    {/if}
</div>
