<script lang="ts">
    import { cn } from "$lib/utils";

    export let tone: "error" | "success" | "warning" = "error";

    const tones = {
        error: "border-destructive/40 bg-destructive/10 text-destructive",
        success: "border-primary/40 bg-primary/10 text-foreground",
        warning: "border-amber-500/50 bg-amber-500/10 text-foreground"
    };
</script>

<div class={cn("rounded-md border px-3 py-2 text-sm", tones[tone])} role={tone === "error" ? "alert" : "status"}>
    <slot />
</div>
