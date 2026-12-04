<script lang="ts">
    import { auth as authApi } from "$lib/api/client";
    import { goto } from "$app/navigation";

    let username = "";
    let email = "";
    let password = "";
    let confirmPassword = "";
    let loading = false;
    let error = "";
    let success = false;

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

<div class="min-h-screen flex items-center justify-center bg-muted p-4">
    <div class="ui-card w-full max-w-sm p-6 shadow-xl">
        <div class="flex flex-col gap-5">
            <div class="flex flex-col items-center gap-2 mb-2">
                <img src="/logo.svg" alt="keepcrumb" class="h-12" />
                <h1 class="text-2xl font-bold">Create account</h1>
                <p class="text-sm text-foreground/80">Join keepcrumb today</p>
            </div>

            {#if success}
                <div class="ui-notice-success">
                    <svg xmlns="http://www.w3.org/2000/svg" class="w-5 h-5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                        <path d="M22 11.08V12a10 10 0 1 1-5.93-9.14" /><polyline points="22 4 12 14.01 9 11.01" />
                    </svg>
                    Account created! Redirecting to login…
                </div>
            {:else}
                <form on:submit|preventDefault={submit} class="flex flex-col gap-3">
                    <label class="ui-field">
                        <span class="ui-label">Username</span>
                        <input type="text" placeholder="johndoe" class="ui-input" bind:value={username} autocomplete="username" required />
                    </label>

                    <label class="ui-field">
                        <span class="ui-label">Email</span>
                        <input type="email" placeholder="john@example.com" class="ui-input" bind:value={email} autocomplete="email" required />
                    </label>

                    <label class="ui-field">
                        <span class="ui-label">Password</span>
                        <input type="password" placeholder="Min. 8 characters" class="ui-input" bind:value={password} autocomplete="new-password" required />
                    </label>

                    <label class="ui-field">
                        <span class="ui-label">Confirm password</span>
                        <input type="password" placeholder="Repeat password" class="ui-input" bind:value={confirmPassword} autocomplete="new-password" required />
                    </label>

                    {#if error}
                        <div class="ui-error">{error}</div>
                    {/if}

                    <button type="submit" class="h-10 px-4 py-2 bg-primary text-primary-foreground hover:bg-primary/90 rounded-md inline-flex items-center justify-center gap-2 text-sm font-medium mt-1 disabled:opacity-50" disabled={loading}>
                        {#if loading}<span class="ui-spinner h-4 w-4" />{/if}
                        Create account
                    </button>
                </form>

                <p class="text-center text-sm text-foreground/80">
                    Already have an account?
                    <a href="/login" class="text-primary font-medium hover:underline">Sign in</a>
                </p>
            {/if}
        </div>
    </div>
</div>
