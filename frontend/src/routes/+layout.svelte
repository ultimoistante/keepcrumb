<script lang="ts">
    import "../app.css";
    import { Toaster } from "svelte-sonner";
    import Spinner from "$lib/components/app/Spinner.svelte";
    import { palette } from "$lib/stores/palette";
    import { onMount } from "svelte";
    import { goto } from "$app/navigation";
    import { page } from "$app/stores";
    import { authStore, isAuthenticated } from "$lib/stores/auth";
    import { resolvedTheme, theme } from "$lib/stores/theme";
    import { setup } from "$lib/api/client";
    import { appInitialized, allowSelfRegistration } from "$lib/stores/appState";

    interface Props {
        children?: import('svelte').Snippet;
    }

    let { children }: Props = $props();

    const PUBLIC_ROUTES = ["/login", "/register"];

    let setupChecked = $state(false);

    onMount(async () => {
        try {
            const status = await setup.status();
            appInitialized.set(status.initialized);
            allowSelfRegistration.set(status.allow_self_registration);
        } catch {
            appInitialized.set(true); // if check fails, don't block the app
        }
        setupChecked = true;
        await authStore.init();
    });

    // Route guard
    $effect(() => {
        const path = $page.url.pathname;
        const isSetupRoute = path.startsWith("/setup");
        const isPublic = PUBLIC_ROUTES.some((r) => path.startsWith(r));

        if (setupChecked) {
            if (!$appInitialized) {
                // App not set up yet — only /setup is allowed
                if (!isSetupRoute) goto("/setup");
            } else if (!$authStore.loading) {
                // App is initialized — /setup is no longer accessible
                if (isSetupRoute) {
                    goto($isAuthenticated ? "/" : "/login");
                } else if (!$isAuthenticated && !isPublic) {
                    goto("/login");
                } else if ($isAuthenticated && isPublic) {
                    goto("/");
                }
            }
        }
    });
</script>

<Toaster theme={$resolvedTheme} position="bottom-right" toastOptions={{ classes: { toast: "!bg-popover !text-popover-foreground !border-border" } }} />

<div data-ui-theme={$theme} data-ui-palette={$palette} class="min-h-screen bg-background text-foreground transition-colors duration-200">
    {#if !setupChecked || (!$appInitialized && !$page.url.pathname.startsWith("/setup")) || $authStore.loading}
        <div class="flex items-center justify-center min-h-screen">
            <Spinner class="h-8 w-8 text-primary" />
        </div>
    {:else}
        {@render children?.()}
    {/if}
</div>
