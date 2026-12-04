<script lang="ts">
    import Ellipsis from "@lucide/svelte/icons/ellipsis";
    import Lock from "@lucide/svelte/icons/lock";
    import Notebook from "@lucide/svelte/icons/notebook";
    import Pencil from "@lucide/svelte/icons/pencil";
    import Pin from "@lucide/svelte/icons/pin";
    import Trash2 from "@lucide/svelte/icons/trash-2";
    import { goto } from "$app/navigation";
    import { page } from "$app/stores";
    import * as DropdownMenu from "$lib/components/ui/dropdown-menu";
    import type { Tag } from "$lib/api/client";
    import type { NoteFilter } from "$lib/notes/filter";
    import { notesStore } from "$lib/stores/notes";
    import { tagsStore } from "$lib/stores/tags";
    import { noteFilter } from "$lib/stores/view";
    import { cn } from "$lib/utils";
    import UserMenu from "./UserMenu.svelte";


    function choose(filter: NoteFilter) {
        noteFilter.set(filter);
        onnavigate?.();
        if ($page.url.pathname !== "/") goto("/");
    }

    interface Props {
        onnavigate?: () => void;
        oneditTag: (tag: Tag) => void;
        ondeleteTag: (tag: Tag) => void;
    }

    let { onnavigate, oneditTag, ondeleteTag }: Props = $props();

    let onHome = $derived($page.url.pathname === "/");
    let views = $derived([
        { kind: "all" as const, label: "All notes", icon: Notebook, count: $notesStore.length },
        { kind: "pinned" as const, label: "Pinned", icon: Pin, count: $notesStore.filter((n) => n.is_pinned).length },
        { kind: "secret" as const, label: "Secret", icon: Lock, count: $notesStore.filter((n) => n.is_secret).length }
    ]);
    let tagCounts = $derived(Object.fromEntries($tagsStore.map((tag) => [tag.id, $notesStore.filter((n) => n.tags?.some((t) => t.id === tag.id)).length])));

    const item = "flex w-full min-w-0 items-center gap-2 rounded-md px-2 py-2 text-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";
    const idle = "text-muted-foreground hover:bg-accent hover:text-accent-foreground";
    const active = "bg-accent font-medium text-accent-foreground";
</script>

<div class="flex h-full min-h-0 flex-col gap-1 p-3">
    <a href="/" class="mb-2 self-start rounded-md px-1 py-1" onclick={() => choose({ kind: "all" })}>
        <img src="/logo.svg" alt="keepcrumb" class="h-8" />
    </a>

    <nav class="min-h-0 flex-1 overflow-y-auto" aria-label="Notes">
        {#each views as view (view.kind)}
            {@const selected = onHome && $noteFilter.kind === view.kind}
            <button type="button" class={cn(item, selected ? active : idle)} aria-current={selected ? "page" : undefined} onclick={() => choose({ kind: view.kind })}>
                <view.icon class="h-4 w-4 shrink-0" />
                <span class="truncate">{view.label}</span>
                <span class="ml-auto text-xs tabular-nums">{view.count}</span>
            </button>
        {/each}

        <p class="mb-1 mt-4 px-2 text-xs font-semibold uppercase tracking-wider text-muted-foreground">Tags</p>
        {#each $tagsStore as tag (tag.id)}
            {@const selected = onHome && $noteFilter.kind === "tag" && $noteFilter.id === tag.id}
            <div class={cn("group flex items-center rounded-md pr-1 transition-colors", selected ? active : "hover:bg-accent")}>
                <button type="button" class={cn(item, selected ? "" : "text-muted-foreground group-hover:text-accent-foreground")} aria-current={selected ? "page" : undefined} onclick={() => choose({ kind: "tag", id: tag.id })}>
                    <span class="w-4 shrink-0 text-center">{tag.emoji || "#"}</span>
                    <span class="truncate">{tag.name}</span>
                    <span class="ml-auto text-xs tabular-nums">{tagCounts[tag.id] ?? 0}</span>
                </button>
                <DropdownMenu.Root>
                    <DropdownMenu.Trigger class="grid h-7 w-7 shrink-0 place-items-center rounded-md text-muted-foreground hover:bg-background focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring md:opacity-0 md:focus-visible:opacity-100 md:group-hover:opacity-100 md:data-[state=open]:opacity-100" aria-label={`Options for tag ${tag.name}`}>
                        <Ellipsis class="h-4 w-4" />
                    </DropdownMenu.Trigger>
                    <DropdownMenu.Content class="z-[60] w-40" align="end">
                        <DropdownMenu.Item onSelect={() => oneditTag(tag)}><Pencil class="h-4 w-4" />Edit</DropdownMenu.Item>
                        <DropdownMenu.Item variant="destructive" onSelect={() => ondeleteTag(tag)}><Trash2 class="h-4 w-4" />Delete</DropdownMenu.Item>
                    </DropdownMenu.Content>
                </DropdownMenu.Root>
            </div>
        {:else}
            <p class="px-2 text-xs text-muted-foreground">No tags yet. Create one in a note.</p>
        {/each}
    </nav>

    <div class="border-t pt-2">
        <UserMenu />
    </div>
</div>
