<script lang="ts">
    import AppShell from "$lib/components/app/AppShell.svelte";
    import { platform } from "$platform";
    import AppearanceCard from "$lib/components/settings/AppearanceCard.svelte";
    import ServerCard from "$lib/components/settings/ServerCard.svelte";
    import VaultCard from "$lib/components/settings/VaultCard.svelte";
    import * as Card from "$lib/components/ui/card";
    import { currentUser } from "$lib/stores/auth";
</script>

<svelte:head>
    <title>Settings — keepcrumb</title>
</svelte:head>

<AppShell title="Settings">
    <div class="mx-auto grid max-w-2xl gap-4">
        <Card.Root class="flex-row items-center gap-3 p-4 text-base">
            <span class="grid h-10 w-10 shrink-0 place-items-center rounded-full bg-primary font-semibold text-primary-foreground">
                {$currentUser?.username?.[0]?.toUpperCase() ?? "?"}
            </span>
            <div class="min-w-0">
                <p class="truncate font-semibold">{$currentUser?.username}</p>
                <p class="truncate text-sm text-muted-foreground">{$currentUser?.email}</p>
            </div>
        </Card.Root>
        <AppearanceCard />
        <VaultCard />
        {#if platform.server}<ServerCard />{/if}
    </div>
</AppShell>
