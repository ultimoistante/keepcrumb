<script lang="ts">
    import AuthCard from "$lib/components/app/AuthCard.svelte";
    import Field from "$lib/components/app/Field.svelte";
    import FormMessage from "$lib/components/app/FormMessage.svelte";
    import Spinner from "$lib/components/app/Spinner.svelte";
    import { Button } from "$lib/components/ui/button";
    import { auth as authApi } from "$lib/api/client";
    import { goto } from "$app/navigation";

    let username = $state("");
    let email = $state("");
    let password = $state("");
    let confirmPassword = $state("");
    let loading = $state(false);
    let error = $state("");
    let success = $state(false);

    async function submit() {
        error = "";
        if (password !== confirmPassword) {
            error = "Passwords do not match";
            return;
        }
        loading = true;
        try {
            await authApi.register(username, email, password);
            success = true;
            setTimeout(() => goto("/login"), 1500);
        } catch (e: unknown) {
            error = e instanceof Error ? e.message : "Registration failed";
        } finally {
            loading = false;
        }
    }
</script>

<svelte:head>
    <title>Create account — keepcrumb</title>
</svelte:head>

<AuthCard title="Create account" description="Join keepcrumb today">
    {#if success}
        <FormMessage tone="success">Account created! Redirecting to login…</FormMessage>
    {:else}
        <form class="grid gap-4" onsubmit={(e) => { e.preventDefault(); submit(); }}>
            <Field id="register-username" label="Username" autocomplete="username" required bind:value={username} />
            <Field id="register-email" label="Email" type="email" autocomplete="email" required bind:value={email} />
            <Field id="register-password" label="Password" type="password" placeholder="Min. 8 characters" autocomplete="new-password" required bind:value={password} />
            <Field id="register-confirm" label="Confirm password" type="password" autocomplete="new-password" required bind:value={confirmPassword} />
            {#if error}<FormMessage>{error}</FormMessage>{/if}
            <Button type="submit" disabled={loading}>
                {#if loading}<Spinner class="mr-2" />{/if}Create account
            </Button>
        </form>
        <p class="text-center text-sm text-muted-foreground">
            Already have an account?
            <a href="/login" class="font-medium text-primary hover:underline">Sign in</a>
        </p>
    {/if}
</AuthCard>
