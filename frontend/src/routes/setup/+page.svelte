<script lang="ts">
    import AuthCard from "$lib/components/app/AuthCard.svelte";
    import Field from "$lib/components/app/Field.svelte";
    import FormMessage from "$lib/components/app/FormMessage.svelte";
    import Spinner from "$lib/components/app/Spinner.svelte";
    import { Button } from "$lib/components/ui/button";
    import { Checkbox } from "$lib/components/ui/checkbox";
    import { Label } from "$lib/components/ui/label";
    import { goto } from "$app/navigation";
    import { setup, ApiError } from "$lib/api/client";
    import { authStore } from "$lib/stores/auth";
    import { appInitialized } from "$lib/stores/appState";

    let username = $state("admin");
    let setupToken = $state("");
    let email = $state("");
    let password = $state("");
    let confirmPassword = $state("");
    let allowSelfReg = $state(true);
    let loading = $state(false);
    let error = $state("");

    async function initialize() {
        error = "";
        if (!username.trim() || !email.trim() || !password) {
            error = "All fields are required.";
            return;
        }
        if (password !== confirmPassword) {
            error = "Passwords do not match.";
            return;
        }
        if (password.length < 8) {
            error = "Password must be at least 8 characters.";
            return;
        }

        loading = true;
        try {
            await setup.initialize({
                username: username.trim(),
                email: email.trim(),
                password,
                allow_self_registration: allowSelfReg,
                setup_token: setupToken.trim(),
            });
            // Mark app as initialized BEFORE navigating so the layout guard allows it
            appInitialized.set(true);
            // Auto-login with the admin credentials just created
            await authStore.login(username.trim(), password);
            goto("/");
        } catch (e) {
            error = e instanceof ApiError ? e.message : "Initialization failed. Please try again.";
        } finally {
            loading = false;
        }
    }
</script>

<svelte:head>
    <title>First-time setup — keepcrumb</title>
</svelte:head>

<AuthCard title="First-time setup" description="Create the administrator account to get started.">
    <form class="grid gap-4" onsubmit={(e) => { e.preventDefault(); initialize(); }}>
        <Field id="setup-token" label="Setup token" class="font-mono" hint="Printed in the server log at first start." autocomplete="off" required bind:value={setupToken} />
        <Field id="username" label="Username" autocomplete="username" required bind:value={username} />
        <Field id="email" label="Email" type="email" autocomplete="email" required bind:value={email} />
        <Field id="password" label="Password" type="password" placeholder="At least 8 characters" autocomplete="new-password" required bind:value={password} />
        <Field id="confirm-password" label="Confirm password" type="password" autocomplete="new-password" required bind:value={confirmPassword} />
        <div class="flex items-start gap-2 border-t pt-4">
            <Checkbox id="self-reg" class="mt-0.5" bind:checked={allowSelfReg} aria-describedby="self-reg-help" />
            <div class="grid gap-1">
                <Label for="self-reg">Allow users to self-register</Label>
                <p id="self-reg-help" class="text-xs text-muted-foreground">If enabled, anyone can create an account. If disabled, only the admin can manage users.</p>
            </div>
        </div>
        {#if error}<FormMessage>{error}</FormMessage>{/if}
        <Button type="submit" disabled={loading}>
            {#if loading}<Spinner class="mr-2" />{/if}Initialize keepcrumb
        </Button>
    </form>
</AuthCard>
