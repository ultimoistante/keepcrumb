<script lang="ts">
    import Notebook from "@lucide/svelte/icons/notebook";
    import Settings from "@lucide/svelte/icons/settings";
    import Users from "@lucide/svelte/icons/users";
    import { page } from "$app/stores";
    import { currentUser } from "$lib/stores/auth";
    import { noteFilter } from "$lib/stores/view";
    import { cn } from "$lib/utils";

    let items = $derived([
        { href: "/", label: "Notes", icon: Notebook },
        { href: "/settings", label: "Settings", icon: Settings },
        ...($currentUser?.is_admin ? [{ href: "/admin", label: "Users", icon: Users }] : [])
    ]);
</script>

<!-- Thumb navigation for narrow screens; the sidebar covers wider ones. -->
<nav class="fixed inset-x-0 bottom-0 z-30 flex border-t bg-sidebar pb-(--safe-bottom) md:hidden" aria-label="Main">
    {#each items as item (item.href)}
        {@const current = $page.url.pathname === item.href}
        <a href={item.href} aria-current={current ? "page" : undefined} class={cn("flex h-14 flex-1 flex-col items-center justify-center gap-0.5 text-xs focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none focus-visible:ring-inset", current ? "font-medium text-primary" : "text-muted-foreground")} onclick={() => item.href === "/" && noteFilter.set({ kind: "all" })}>
            <item.icon class="h-5 w-5" />
            {item.label}
        </a>
    {/each}
</nav>
