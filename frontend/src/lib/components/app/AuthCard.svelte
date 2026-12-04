<script lang="ts">
    import * as Card from "$lib/components/ui/card";
    import ThemeToggle from "./ThemeToggle.svelte";

    interface Props {
        title: string;
        description?: string;
        children?: import('svelte').Snippet;
        below?: import('svelte').Snippet;
    }

    let {
        title,
        description = "",
        children,
        below
    }: Props = $props();
</script>

<main class="relative flex min-h-screen flex-col items-center justify-center gap-6 bg-sidebar px-4 py-10">
    <div class="absolute top-[calc(1rem+var(--safe-top))] right-4"><ThemeToggle /></div>
    <img src="/logo.svg" alt="keepcrumb" class="h-12" />
    <Card.Root class="w-full max-w-sm shadow-md">
        <Card.Header class="space-y-1.5 text-center">
            <Card.Title role="heading" aria-level={1} class="text-xl font-semibold">{title}</Card.Title>
            {#if description}<Card.Description>{description}</Card.Description>{/if}
        </Card.Header>
        <Card.Content class="grid gap-4">
            {@render children?.()}
        </Card.Content>
    </Card.Root>
    {@render below?.()}
</main>
