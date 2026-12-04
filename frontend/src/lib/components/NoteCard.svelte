<script lang="ts">
    import Lock from "@lucide/svelte/icons/lock";
    import Paperclip from "@lucide/svelte/icons/paperclip";
    import Pin from "@lucide/svelte/icons/pin";
    import PinOff from "@lucide/svelte/icons/pin-off";
    import Trash2 from "@lucide/svelte/icons/trash-2";
    import { Badge } from "$lib/components/ui/badge";
    import { Button } from "$lib/components/ui/button";
    import * as Card from "$lib/components/ui/card";
    import type { Note } from "$lib/api/client";
    import { toast } from "svelte-sonner";
    import { appearanceClass, appearanceStyle } from "$lib/notes/appearance";
    import { previewTasks } from "$lib/notes/checklist";
    import { notesStore } from "$lib/stores/notes";
    import AppearancePicker from "./note/AppearancePicker.svelte";
    import { shortDate } from "$lib/notes/format";
    import { sanitizeHtml } from "$lib/sanitize";
    import { cn } from "$lib/utils";

    interface Props {
        onopen: (note: Note) => void;
        ondelete: (id: string) => void;
        ontogglepin: (id: string) => void;
        note: Note;
    }

    let { note, onopen, ondelete, ontogglepin }: Props = $props();


    async function restyle(patch: { color?: string; background?: string }) {
        try {
            await notesStore.update(note.id, patch);
        } catch (e) {
            toast.error(e instanceof Error ? e.message : "Failed to update note");
        }
    }

    let title = $derived(note.title || "Untitled");
    let preview = $derived(previewTasks(sanitizeHtml(note.body)));
</script>

<Card.Root class={cn("group relative min-w-0 gap-2 p-4 text-base transition-shadow hover:shadow-md focus-within:ring-2 focus-within:ring-ring", appearanceClass(note.color, note.background))} style={appearanceStyle(note.color, note.background)}>
    <!-- Covers the card, so the whole surface opens the note without nesting buttons. -->
    <button type="button" class="absolute inset-0 z-0 rounded-lg focus:outline-none" aria-label={`Open note ${title}`} onclick={() => onopen(note)}></button>

    <div class="pointer-events-none flex items-start gap-2">
        <h3 class="line-clamp-2 min-w-0 flex-1 break-words font-semibold leading-snug">{title}</h3>
        <div class="pointer-events-auto relative z-10 -mr-2 -mt-1.5 flex shrink-0 transition-opacity [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-focus-within:opacity-100 [@media(hover:hover)]:group-hover:opacity-100 has-[[data-state=open]]:!opacity-100">
            <AppearancePicker color={note.color} background={note.background} onchange={restyle} />
            <Button variant="ghost" size="icon" class="h-8 w-8" aria-label={note.is_pinned ? "Unpin" : "Pin"} title={note.is_pinned ? "Unpin" : "Pin"} onclick={() => ontogglepin(note.id)}>
                {#if note.is_pinned}<PinOff class="h-4 w-4" />{:else}<Pin class="h-4 w-4" />{/if}
            </Button>
            <Button variant="ghost" size="icon" class="h-8 w-8 hover:text-destructive" aria-label="Delete" title="Delete" onclick={() => ondelete(note.id)}>
                <Trash2 class="h-4 w-4" />
            </Button>
        </div>
    </div>

    {#if note.is_secret && note.is_locked}
        <p class="pointer-events-none flex items-center gap-2 py-3 text-sm text-muted-foreground"><Lock class="h-4 w-4" />Locked content</p>
    {:else if note.body}
        <div class="note-preview prose prose-sm note-prose pointer-events-none max-h-32 max-w-none overflow-hidden break-words">
            {@html preview.html}
        </div>
        {#if preview.completed}
            <p class="pointer-events-none text-sm text-muted-foreground">{preview.completed} completed</p>
        {/if}
    {:else}
        <p class="pointer-events-none text-sm italic text-muted-foreground">Empty note</p>
    {/if}

    <div class="pointer-events-none mt-auto flex flex-wrap items-center gap-1.5 pt-1 text-xs text-muted-foreground">
        {#each note.tags ?? [] as tag (tag.id)}
            <Badge variant="secondary" class="max-w-[8rem] font-medium"><span class="truncate">{tag.emoji ? `${tag.emoji} ` : ""}{tag.name}</span></Badge>
        {/each}
        {#if note.is_secret}
            <Badge variant="outline" class="gap-1 font-medium"><Lock class="h-3 w-3" />Secret</Badge>
        {/if}
        <span class="ml-auto flex items-center gap-2">
            {#if note.is_pinned}<Pin class="h-3.5 w-3.5 fill-current text-primary" aria-label="Pinned" />{/if}
            {#if note.attachment_count > 0}
                <span class="flex items-center gap-0.5"><Paperclip class="h-3.5 w-3.5" />{note.attachment_count}</span>
            {/if}
            <time datetime={note.updated_at} title={new Date(note.updated_at).toLocaleString()}>{shortDate(note.updated_at)}</time>
        </span>
    </div>
</Card.Root>
