<script lang="ts">
    import { Badge } from "$lib/components/ui/badge";
    import { Button } from "$lib/components/ui/button";
    import * as Card from "$lib/components/ui/card";
    import { auth as authApi } from "$lib/api/client";
    import { authStore, currentUser } from "$lib/stores/auth";
    import Field from "../app/Field.svelte";
    import FormMessage from "../app/FormMessage.svelte";
    import Segmented from "../app/Segmented.svelte";
    import Spinner from "../app/Spinner.svelte";
    import VaultMigration from "./VaultMigration.svelte";

    let vaultType: "pin" | "password" = "pin";
    let oldCredential = "";
    let credential = "";
    let confirm = "";
    let loading = false;
    let error = "";
    let success = "";

    async function save() {
        error = "";
        success = "";
        if (credential !== confirm) {
            error = "Credentials do not match";
            return;
        }
        if (vaultType === "pin") {
            if (!/^\d{4,8}$/.test(credential)) {
                error = "PIN must be 4-8 digits";
                return;
            }
        } else if (credential.length < 6) {
            error = "Vault password must be at least 6 characters";
            return;
        }
        if ($currentUser?.has_vault && !oldCredential) {
            error = "Current credential is required to update the vault";
            return;
        }
        loading = true;
        try {
            if ($currentUser?.has_vault) {
                await authApi.setVaultCredential(vaultType, oldCredential, credential);
                success = `Vault ${vaultType === "pin" ? "PIN" : "password"} updated. Both PIN and password unlock the same notes.`;
            } else {
                await authApi.setupVault(vaultType, credential);
                success = "Vault credential saved successfully!";
            }
            oldCredential = "";
            credential = "";
            confirm = "";
            // Refresh user info to reflect has_vault
            authStore.setUser(await authApi.me());
        } catch (e: unknown) {
            error = e instanceof Error ? e.message : "Failed to save vault credential";
        } finally {
            loading = false;
        }
    }

    $: existing = $currentUser?.has_vault ?? false;
    $: noun = vaultType === "pin" ? "PIN" : "vault password";
</script>

<Card.Root>
    <Card.Header>
        <div class="flex items-center justify-between gap-2">
            <Card.Title tag="h2" class="text-lg">Secret notes vault</Card.Title>
            <Badge variant={existing ? "default" : "outline"}>{existing ? "Configured" : "Not set"}</Badge>
        </div>
        <Card.Description>A PIN or vault password encrypts your secret notes. It is separate from your login password.</Card.Description>
    </Card.Header>
    <Card.Content class="grid gap-4">
        {#if $currentUser?.vault_needs_migration}
            <VaultMigration on:upgraded={(e) => (success = e.detail)} />
        {:else}
            <p class="text-sm text-muted-foreground">
                {existing ? "Set or replace your PIN or vault password. Authorise the change with any credential you already have. Secret notes are not re-encrypted." : "This credential is used to derive the encryption key, so keep it safe."}
            </p>
            <form class="grid gap-4" on:submit|preventDefault={save}>
                <div class="grid gap-2">
                    <span class="text-sm font-medium">Credential type</span>
                    <div><Segmented label="Credential type" value={vaultType} options={[{ value: "pin", label: "Numeric PIN" }, { value: "password", label: "Password" }]} onChange={(v) => (vaultType = v)} /></div>
                </div>
                {#if existing}
                    <Field id="vault-old-cred" label="Current PIN or vault password" type="password" autocomplete="current-password" bind:value={oldCredential} />
                {/if}
                <Field id="vault-cred" label={`${existing ? "New " : ""}${vaultType === "pin" ? "PIN (4-8 digits)" : "vault password"}`} type="password" autocomplete="off" inputmode={vaultType === "pin" ? "numeric" : "text"} bind:value={credential} />
                <Field id="vault-confirm" label={`Confirm ${existing ? "new " : ""}${noun}`} type="password" autocomplete="off" inputmode={vaultType === "pin" ? "numeric" : "text"} bind:value={confirm} />
                {#if error}<FormMessage>{error}</FormMessage>{/if}
                <Button type="submit" class="justify-self-start" disabled={loading || !credential || !confirm || (existing && !oldCredential)}>
                    {#if loading}<Spinner class="mr-2" />{/if}
                    {existing ? "Update vault credential" : "Set vault credential"}
                </Button>
            </form>
        {/if}
        {#if success}<FormMessage tone="success">{success}</FormMessage>{/if}
    </Card.Content>
</Card.Root>
