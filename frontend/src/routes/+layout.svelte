<script lang="ts">
    import "../app.css";
    import { Toaster } from "svelte-sonner";
    import Spinner from "$lib/components/app/Spinner.svelte";
    import { palette } from "$lib/stores/palette";
    import { onMount } from "svelte";
    import { goto } from "$app/navigation";
    import { page } from "$app/stores";
    import { platform } from "$platform";
    import { handleBack } from "$lib/platform/back";
    import AuthCard from "$lib/components/app/AuthCard.svelte";
    import ServerForm from "$lib/components/app/ServerForm.svelte";
    import { Button } from "$lib/components/ui/button";
    import { useServer } from "$lib/session";
    import { connection, start } from "$lib/startup";
    import { authStore, isAuthenticated } from "$lib/stores/auth";
    import { resolvedTheme, theme } from "$lib/stores/theme";
    import { appInitialized } from "$lib/stores/appState";

    interface Props {
        children?: import('svelte').Snippet;
    }

    let { children }: Props = $props();

    const PUBLIC_ROUTES = ["/login", "/register"];

    let onServerRoute = $derived($page.url.pathname.startsWith("/server"));
    let ready = $derived($connection === "ready");

    onMount(start);

    onMount(() =>
        platform.backButton?.listen((canGoBack) =>
            handleBack({
                overlayOpen: !!document.querySelector(":is([role=dialog], [role=alertdialog], [role=menu])[data-state=open]"),
                path: $page.url.pathname,
                canGoBack,
                // Dialogs and menus already close on Escape.
                closeOverlay: () => (document.activeElement ?? document.body).dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })),
                goBack: () => history.back(),
                goHome: () => goto("/"),
                exit: () => platform.backButton?.exit()
            })
        )
    );

    $effect(() => platform.setDarkBars?.($resolvedTheme === "dark"));

    // Route guard
    $effect(() => {
        const path = $page.url.pathname;
        const isSetupRoute = path.startsWith("/setup");
        const isServerRoute = path.startsWith("/server");
        const isPublic = PUBLIC_ROUTES.some((r) => path.startsWith(r));

        if (isServerRoute) {
            if (!platform.server) goto("/"); // the web app has no server to choose
        } else if ($connection === "no-server") {
            goto("/server");
        } else if (ready) {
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

<Toaster theme={$resolvedTheme} position="bottom-right" mobileOffset={{ bottom: "calc(8.5rem + var(--safe-bottom))" }} toastOptions={{ classes: { toast: "!bg-popover !text-popover-foreground !border-border" } }} />

<div data-ui-theme={$theme} data-ui-palette={$palette} class="min-h-screen bg-background text-foreground transition-colors duration-200">
    {#if onServerRoute && platform.server && $connection !== "checking"}
        {@render children?.()}
    {:else if $connection === "unreachable"}
        <AuthCard title="Cannot reach the server" description="Check your connection, then try again.">
            <Button onclick={start}>Retry</Button>
            <ServerForm onconnect={useServer} />
        </AuthCard>
    {:else if !ready || (!$appInitialized && !$page.url.pathname.startsWith("/setup")) || $authStore.loading}
        <div class="flex items-center justify-center min-h-screen">
            <Spinner class="h-8 w-8 text-primary" />
        </div>
    {:else}
        {@render children?.()}
    {/if}
</div>
