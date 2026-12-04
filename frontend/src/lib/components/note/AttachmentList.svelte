<script lang="ts">
    import Download from "@lucide/svelte/icons/download";
    import File from "@lucide/svelte/icons/file";
    import FileAudio from "@lucide/svelte/icons/file-audio";
    import FileImage from "@lucide/svelte/icons/file-image";
    import FileText from "@lucide/svelte/icons/file-text";
    import FileVideo from "@lucide/svelte/icons/file-video";
    import X from "@lucide/svelte/icons/x";
    import { onDestroy } from "svelte";
    import { toast } from "svelte-sonner";
    import { Button } from "$lib/components/ui/button";
    import * as Dialog from "$lib/components/ui/dialog";
    import { attachments as attachmentsApi, type Attachment } from "$lib/api/client";
    import Spinner from "../app/Spinner.svelte";

    interface Props {
        ondeleted?: (id: string) => void;
        attachments?: Attachment[];
        removable?: boolean;
    }

    let { attachments = [], removable = false, ondeleted }: Props = $props();


    // Media previews need an authenticated fetch turned into an object URL.
    let blobUrls: Record<string, string> = $state({});
    const requested = new Set<string>();
    let preview: Attachment | null = $state(null);
    let destroyed = false;

    const isMedia = (a: Attachment) => a.mime_type.startsWith("audio/") || a.mime_type.startsWith("image/");

    async function load(id: string) {
        requested.add(id);
        try {
            const url = await attachmentsApi.fetchBlobUrl(id);
            if (destroyed) URL.revokeObjectURL(url);
            else blobUrls = { ...blobUrls, [id]: url };
        } catch {
            // The row stays usable; only the inline preview is missing.
        }
    }

    $effect(() => {
        attachments.filter((a) => isMedia(a) && !requested.has(a.id)).forEach((a) => load(a.id));
    });

    onDestroy(() => {
        destroyed = true;
        Object.values(blobUrls).forEach((url) => URL.revokeObjectURL(url));
    });

    function icon(mime: string) {
        if (mime.startsWith("image/")) return FileImage;
        if (mime.startsWith("audio/")) return FileAudio;
        if (mime.startsWith("video/")) return FileVideo;
        if (mime.includes("pdf")) return FileText;
        return File;
    }

    function formatSize(bytes: number): string {
        if (bytes < 1024) return bytes + " B";
        if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + " KB";
        return (bytes / (1024 * 1024)).toFixed(1) + " MB";
    }

    async function download(att: Attachment) {
        try {
            await attachmentsApi.download(att);
        } catch (e) {
            toast.error("Download failed: " + (e instanceof Error ? e.message : "unknown error"));
        }
    }

    async function remove(id: string) {
        try {
            await attachmentsApi.delete(id);
            if (blobUrls[id]) {
                URL.revokeObjectURL(blobUrls[id]);
                const { [id]: _, ...rest } = blobUrls;
                blobUrls = rest;
            }
            ondeleted?.(id);
        } catch (e) {
            toast.error("Delete failed: " + (e instanceof Error ? e.message : "unknown error"));
        }
    }
</script>

{#if attachments.length}
    <div class="grid gap-2">
        <p class="text-xs font-semibold uppercase tracking-wide text-muted-foreground">Attachments</p>
        {#each attachments as att (att.id)}
            {@const Icon = icon(att.mime_type)}
            <div class="grid gap-2 rounded-md border p-2 text-sm">
                <div class="flex min-w-0 items-center gap-2">
                    <Icon class="h-4 w-4 shrink-0 text-muted-foreground" />
                    <button type="button" class="min-w-0 flex-1 truncate text-left font-medium hover:underline" onclick={() => download(att)}>{att.original_name}</button>
                    <span class="shrink-0 text-xs text-muted-foreground">{formatSize(att.size)}</span>
                    {#if removable}
                        <Button variant="ghost" size="icon" class="h-7 w-7 shrink-0 hover:text-destructive" aria-label="Delete attachment" title="Delete attachment" onclick={() => remove(att.id)}>
                            <X class="h-4 w-4" />
                        </Button>
                    {/if}
                </div>
                {#if isMedia(att)}
                    {#if !blobUrls[att.id]}
                        <p class="flex items-center gap-2 text-xs text-muted-foreground"><Spinner class="h-3 w-3" />Loading preview…</p>
                    {:else if att.mime_type.startsWith("image/")}
                        <button type="button" class="justify-self-start" aria-label={`Preview ${att.original_name}`} onclick={() => (preview = att)}>
                            <img src={blobUrls[att.id]} alt={att.original_name} class="max-h-28 rounded object-cover transition-opacity hover:opacity-80" />
                        </button>
                    {:else}
                        <!-- svelte-ignore a11y_media_has_caption -->
                        <audio controls class="w-full" src={blobUrls[att.id]}></audio>
                    {/if}
                {/if}
            </div>
        {/each}
    </div>
{/if}

<Dialog.Root open={preview !== null} onOpenChange={(next) => !next && (preview = null)}>
    <Dialog.Content class="flex max-h-[94vh] w-auto max-w-[94vw] flex-col items-center p-4 pt-14 sm:max-w-[94vw]">
        <Dialog.Title class="sr-only">{preview?.original_name ?? "Image preview"}</Dialog.Title>
        {#if preview && blobUrls[preview.id]}
            {@const shown = preview}
            <img src={blobUrls[shown.id]} alt={shown.original_name} class="max-h-[72vh] max-w-full rounded-md object-contain" />
            <Button variant="outline" size="sm" onclick={() => download(shown)}><Download class="mr-2 h-4 w-4" />Download</Button>
        {/if}
    </Dialog.Content>
</Dialog.Root>
