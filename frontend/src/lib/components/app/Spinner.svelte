<script lang="ts">
    import Loader from "lucide-svelte/icons/loader-circle";
    import { cn } from "$lib/utils";

    let className = "";
    export { className as class };
</script>

<Loader class={cn("h-4 w-4 animate-spin", className)} aria-hidden="true" />
