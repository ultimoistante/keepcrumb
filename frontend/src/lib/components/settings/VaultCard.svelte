<script lang="ts">
    import { Badge } from "$lib/components/ui/badge";
    import { Button } from "$lib/components/ui/button";
    import * as Card from "$lib/components/ui/card";
    import { auth as authApi } from "$lib/api/client";
    import { authStore, currentUser } from "$lib/stores/auth";
    import Field from "../app/Field.svelte";
    import FormMessage from "../app/FormMessage.svelte";
    import Spinner from "../app/Spinner.svelte";

    let oldPassword = $state("");
    let password = $state("");
    let confirm = $state("");
    let loading = $state(false);
    let error = $state("");
    let success = $state("");

    async function save() {
        error = "";
        success = "";
        if (password.length < 6) {
            error = "Vault password must be at least 6 characters";
            return;
        }
        if (password !== confirm) {
            error = "Passwords do not match";
            return;
        }
        if ($currentUser?.has_vault && !oldPassword) {
            error = "The current vault password is required to change it";
            return;
        }
        loading = true;
        try {
            if ($currentUser?.has_vault) {
                await authApi.changeVaultPassword(oldPassword, password);
                success = "Vault password updated.";
            } else {
                await authApi.setupVault(password);
                success = "Vault password saved.";
            }
            oldPassword = "";
            password = "";
            confirm = "";
            // Refresh user info to reflect has_vault
            authStore.setUser(await authApi.me());
        } catch (e: unknown) {
            error = e instanceof Error ? e.message : "Failed to save the vault password";
        } finally {
            loading = false;
        }
    }

    let existing = $derived($currentUser?.has_vault ?? false);
</script>

<Card.Root>
    <Card.Header>
        <div class="flex items-center justify-between gap-2">
            <Card.Title role="heading" aria-level={2} class="text-lg font-semibold">Secret notes vault</Card.Title>
            <Badge variant={existing ? "default" : "outline"}>{existing ? "Configured" : "Not set"}</Badge>
        </div>
        <Card.Description>A vault password encrypts your secret notes. It is separate from your login password.</Card.Description>
    </Card.Header>
    <Card.Content class="grid gap-4">
        <p class="text-sm text-muted-foreground">
            {existing ? "Change your vault password. Secret notes are not re-encrypted." : "The encryption key depends on this password, so keep it safe: it cannot be recovered."}
        </p>
        <form class="grid gap-4" onsubmit={(e) => { e.preventDefault(); save(); }}>
            {#if existing}
                <Field id="vault-old-password" label="Current vault password" type="password" autocomplete="current-password" bind:value={oldPassword} />
            {/if}
            <Field id="vault-password" label={existing ? "New vault password" : "Vault password"} type="password" autocomplete="new-password" hint="At least 6 characters." bind:value={password} />
            <Field id="vault-confirm" label={existing ? "Confirm new vault password" : "Confirm vault password"} type="password" autocomplete="new-password" bind:value={confirm} />
            {#if error}<FormMessage>{error}</FormMessage>{/if}
            <Button type="submit" class="justify-self-start" disabled={loading || !password || !confirm || (existing && !oldPassword)}>
                {#if loading}<Spinner class="mr-2" />{/if}
                {existing ? "Change vault password" : "Set vault password"}
            </Button>
        </form>
        {#if success}<FormMessage tone="success">{success}</FormMessage>{/if}
    </Card.Content>
</Card.Root>
