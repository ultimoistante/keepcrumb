<script lang="ts">
    import { platform } from "$platform";
    import AuthCard from "$lib/components/app/AuthCard.svelte";
    import Field from "$lib/components/app/Field.svelte";
    import FormMessage from "$lib/components/app/FormMessage.svelte";
    import Spinner from "$lib/components/app/Spinner.svelte";
    import { Button } from "$lib/components/ui/button";
    import { authStore } from "$lib/stores/auth";
    import { goto } from "$app/navigation";
    import { allowSelfRegistration } from "$lib/stores/appState";

    let usernameOrEmail = $state("");
    let password = $state("");
    let loading = $state(false);
    let error = $state("");

    async function submit() {
        error = "";
        loading = true;
        try {
            await authStore.login(usernameOrEmail, password);
            goto("/");
        } catch (e: unknown) {
            error = e instanceof Error ? e.message : "Login failed";
        } finally {
            loading = false;
        }
    }
</script>

<svelte:head>
    <title>Sign in — keepcrumb</title>
</svelte:head>

<AuthCard title="Sign in" description="Sign in to your account">
    <form class="grid gap-4" onsubmit={(e) => { e.preventDefault(); submit(); }}>
        <Field id="login-username" label="Username or email" autocomplete="username" required bind:value={usernameOrEmail} />
        <Field id="login-password" label="Password" type="password" autocomplete="current-password" required bind:value={password} />
        {#if error}<FormMessage>{error}</FormMessage>{/if}
        <Button type="submit" disabled={loading}>
            {#if loading}<Spinner class="mr-2" />{/if}Sign in
        </Button>
    </form>
    {#if $allowSelfRegistration}
        <p class="text-center text-sm text-muted-foreground">
            Don't have an account?
            <a href="/register" class="font-medium text-primary hover:underline">Create one</a>
        </p>
    {/if}
    {#if platform.server}
        <a href="/server" class="text-center text-sm text-muted-foreground hover:underline">Change server</a>
    {/if}
</AuthCard>
