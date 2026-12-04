<script lang="ts">
    import { createEventDispatcher } from "svelte";
    import { Button } from "$lib/components/ui/button";
    import { Checkbox } from "$lib/components/ui/checkbox";
    import { Label } from "$lib/components/ui/label";
    import { auth as authApi, ApiError } from "$lib/api/client";
    import { authStore, currentUser } from "$lib/stores/auth";
    import Field from "../app/Field.svelte";
    import FormMessage from "../app/FormMessage.svelte";
    import Spinner from "../app/Spinner.svelte";

    const dispatch = createEventDispatcher<{ upgraded: string }>();

    // Legacy (v1) vault upgrade
    let pin = "";
    let password = "";
    let force: boolean | "indeterminate" = false;
    let unreadable = 0;
    let loading = false;
    let error = "";

    async function migrate() {
        error = "";
        loading = true;
        try {
            const res = await authApi.migrateVault(pin, password, force === true);
            const message =
                res.unreadable_notes > 0
                    ? `Vault upgraded. ${res.unreadable_notes} note(s) encrypted with an older credential remain locked.`
                    : "Vault upgraded. PIN and password now unlock the same notes.";
            pin = "";
            password = "";
            force = false;
            unreadable = 0;
            dispatch("upgraded", message);
            authStore.setUser(await authApi.me());
        } catch (e: unknown) {
            if (e instanceof ApiError && typeof e.data.unreadable_notes === "number") {
                unreadable = e.data.unreadable_notes;
            }
            error = e instanceof Error ? e.message : "Failed to upgrade vault";
        } finally {
            loading = false;
        }
    }
</script>

<form class="grid gap-4" on:submit|preventDefault={migrate}>
    <FormMessage tone="warning">Your vault uses an older format. Enter your current credentials once to upgrade it. Until then, secret notes cannot be opened. After the upgrade, PIN and password unlock the same notes.</FormMessage>

    {#if $currentUser?.vault_has_pin}
        <Field id="migrate-pin" label="Current PIN" type="password" inputmode="numeric" autocomplete="off" bind:value={pin} />
    {/if}
    {#if $currentUser?.vault_has_password}
        <Field id="migrate-pass" label="Current vault password" type="password" autocomplete="off" bind:value={password} />
    {/if}
    {#if unreadable > 0}
        <div class="flex items-start gap-2">
            <Checkbox id="migrate-force" class="mt-0.5" bind:checked={force} />
            <Label for="migrate-force" class="font-normal leading-snug">Continue anyway. {unreadable} note(s) encrypted with an older credential will stay locked (their content is kept, not deleted).</Label>
        </div>
    {/if}
    {#if error}<FormMessage>{error}</FormMessage>{/if}

    <Button type="submit" class="justify-self-start" disabled={loading || (!!$currentUser?.vault_has_pin && !pin) || (!!$currentUser?.vault_has_password && !password) || (unreadable > 0 && force !== true)}>
        {#if loading}<Spinner class="mr-2" />{/if}Upgrade vault
    </Button>
</form>
