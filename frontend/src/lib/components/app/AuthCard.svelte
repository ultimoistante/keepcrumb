<script lang="ts">
    import * as Card from "$lib/components/ui/card";
    import ThemeToggle from "./ThemeToggle.svelte";

    export let title: string;
    export let description = "";
</script>

<main class="relative flex min-h-screen flex-col items-center justify-center gap-6 bg-sidebar px-4 py-10">
    <div class="absolute right-4 top-4"><ThemeToggle /></div>
    <img src="/logo.svg" alt="keepcrumb" class="h-12" />
    <Card.Root class="w-full max-w-sm shadow-md">
        <Card.Header class="space-y-1.5 text-center">
            <Card.Title tag="h1" class="text-xl">{title}</Card.Title>
            {#if description}<Card.Description>{description}</Card.Description>{/if}
        </Card.Header>
        <Card.Content class="grid gap-4">
            <slot />
        </Card.Content>
    </Card.Root>
    <slot name="below" />
</main>
