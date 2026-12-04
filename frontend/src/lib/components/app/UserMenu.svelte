<script lang="ts">
    import Ellipsis from "@lucide/svelte/icons/ellipsis";
    import LogOut from "@lucide/svelte/icons/log-out";
    import Settings from "@lucide/svelte/icons/settings";
    import Users from "@lucide/svelte/icons/users";
    import * as DropdownMenu from "$lib/components/ui/dropdown-menu";
    import { signOut } from "$lib/session";
    import { currentUser } from "$lib/stores/auth";
</script>

<DropdownMenu.Root>
    <DropdownMenu.Trigger class="flex w-full items-center gap-2 rounded-md p-2 text-sm hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" aria-label="Account menu">
        <span class="grid h-8 w-8 shrink-0 place-items-center rounded-full bg-primary text-sm font-semibold text-primary-foreground">
            {$currentUser?.username?.[0]?.toUpperCase() ?? "?"}
        </span>
        <span class="min-w-0 flex-1 truncate text-left font-medium">{$currentUser?.username ?? ""}</span>
        <Ellipsis class="h-4 w-4 shrink-0 text-muted-foreground" />
    </DropdownMenu.Trigger>
    <DropdownMenu.Content class="z-[60] w-56" side="top" align="start">
        <DropdownMenu.Label class="truncate">{$currentUser?.email ?? $currentUser?.username ?? ""}</DropdownMenu.Label>
        <DropdownMenu.Separator />
        <DropdownMenu.Item>
            {#snippet child({ props })}
                <a href="/settings" {...props}><Settings class="h-4 w-4" />Settings</a>
            {/snippet}
        </DropdownMenu.Item>
        {#if $currentUser?.is_admin}
            <DropdownMenu.Item>
            {#snippet child({ props })}
                <a href="/admin" {...props}><Users class="h-4 w-4" />Users</a>
            {/snippet}
        </DropdownMenu.Item>
        {/if}
        <DropdownMenu.Separator />
        <DropdownMenu.Item onSelect={signOut}><LogOut class="h-4 w-4" />Sign out</DropdownMenu.Item>
    </DropdownMenu.Content>
</DropdownMenu.Root>
