<script lang="ts">
    import Menu from "@lucide/svelte/icons/menu";
    import Plus from "@lucide/svelte/icons/plus";
    import Search from "@lucide/svelte/icons/search";
    import { onMount, tick, type Snippet } from "svelte";
    import { goto } from "$app/navigation";
    import { page } from "$app/stores";
    import { Button } from "$lib/components/ui/button";
    import * as Sheet from "$lib/components/ui/sheet";
    import type { Tag } from "$lib/api/client";
    import { notesStore } from "$lib/stores/notes";
    import { tagsStore } from "$lib/stores/tags";
    import { newNoteRequested, searchQuery } from "$lib/stores/view";
    import BottomBar from "./BottomBar.svelte";
    import DeleteTagDialog from "./DeleteTagDialog.svelte";
    import Sidebar from "./Sidebar.svelte";
    import TagDialog from "./TagDialog.svelte";
    import ThemeToggle from "./ThemeToggle.svelte";

    
    interface Props {
        /** Page heading shown in the top bar; omit it to show the search field. */
        title?: string;
        children?: Snippet<[{ loading: boolean; error: string }]>;
    }

    let { title = "", children }: Props = $props();

    let drawerOpen = $state(false);
    let editingTag: Tag | null = $state(null);
    let deletingTag: Tag | null = $state(null);
    let searchInput = $state<HTMLInputElement>();
    let loading = $state(true);
    let error = $state("");

    onMount(async () => {
        try {
            await Promise.all([notesStore.load(), tagsStore.load()]);
        } catch (e: unknown) {
            error = e instanceof Error ? e.message : "Failed to load notes";
        } finally {
            loading = false;
        }
    });

    async function newNote() {
        newNoteRequested.set(true);
        if ($page.url.pathname !== "/") await goto("/");
    }

    async function onKeydown(e: KeyboardEvent) {
        if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
            // Leave the shortcut to the note editor while a dialog is open.
            if (document.querySelector('[role="dialog"], [role="alertdialog"]')) return;
            e.preventDefault();
            if ($page.url.pathname !== "/") await goto("/");
            await tick();
            (searchInput ?? document.querySelector<HTMLInputElement>("#note-search"))?.focus();
        }
    }

    function editTag(tag: Tag) {
        drawerOpen = false;
        editingTag = tag;
    }

    function deleteTag(tag: Tag) {
        drawerOpen = false;
        deletingTag = tag;
    }
</script>

<svelte:window onkeydown={onKeydown} />

<div class="min-h-screen md:pl-60">
    <aside class="fixed inset-y-0 left-0 z-30 hidden w-60 border-r bg-sidebar md:block">
        <Sidebar oneditTag={editTag} ondeleteTag={deleteTag} />
    </aside>

    <Sheet.Root bind:open={drawerOpen}>
        <Sheet.Content side="left" class="w-72 max-w-[85vw] gap-0 bg-sidebar p-0 pt-(--safe-top) pb-(--safe-bottom) data-[side=left]:w-72">
            <Sheet.Title class="sr-only">Navigation</Sheet.Title>
            <Sidebar onnavigate={() => (drawerOpen = false)} oneditTag={editTag} ondeleteTag={deleteTag} />
        </Sheet.Content>
    </Sheet.Root>

    <header class="sticky top-0 z-20 flex h-[calc(3.5rem+var(--safe-top))] items-center gap-2 border-b bg-background/95 px-3 pt-(--safe-top) backdrop-blur md:px-5">
        <Button variant="ghost" size="icon" class="h-9 w-9 shrink-0 md:hidden" aria-label="Open navigation" onclick={() => (drawerOpen = true)}>
            <Menu class="h-5 w-5" />
        </Button>

        {#if title}
            <h1 class="min-w-0 flex-1 truncate text-lg font-semibold">{title}</h1>
        {:else}
            <label class="flex h-9 min-w-0 max-w-md flex-1 items-center gap-2 rounded-md border border-input bg-card px-3 text-sm focus-within:ring-2 focus-within:ring-ring">
                <Search class="h-4 w-4 shrink-0 text-muted-foreground" />
                <input id="note-search" bind:this={searchInput} type="search" class="w-full min-w-0 bg-transparent outline-none placeholder:text-muted-foreground" placeholder="Search notes…" aria-label="Search notes" bind:value={$searchQuery} />
                <kbd class="hidden shrink-0 whitespace-nowrap rounded border bg-muted px-1.5 text-[10px] text-muted-foreground lg:inline">Ctrl K</kbd>
            </label>
            <div class="hidden flex-1 md:block"></div>
        {/if}

        <ThemeToggle />
        <Button class="hidden h-9 shrink-0 px-3 md:inline-flex" aria-label="New note" onclick={newNote}>
            <Plus class="h-4 w-4" />New note
        </Button>
    </header>

    <!-- Room below for the bottom bar and the floating button. -->
    <main class="p-3 pb-[calc(8.5rem+var(--safe-bottom))] md:p-5">
        {@render children?.({ loading, error })}
    </main>

    {#if !title}
        <Button size="icon" class="fixed right-4 bottom-[calc(4.5rem+var(--safe-bottom))] z-30 size-14 rounded-full shadow-lg md:hidden" aria-label="New note" onclick={newNote}>
            <Plus class="size-6" />
        </Button>
    {/if}
    <BottomBar />
</div>

<TagDialog tag={editingTag} onclose={() => (editingTag = null)} />
<DeleteTagDialog tag={deletingTag} onclose={() => (deletingTag = null)} />
