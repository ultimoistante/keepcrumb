<script lang="ts">
    import { platform } from "$platform";
    import { Button } from "$lib/components/ui/button";
    import { checkServer, normalizeServerUrl, validateServerUrl } from "$lib/platform/serverUrl";
    import Field from "./Field.svelte";
    import FormMessage from "./FormMessage.svelte";
    import Spinner from "./Spinner.svelte";

    interface Props {
        onconnect: (url: string) => void | Promise<void>;
    }

    let { onconnect }: Props = $props();

    let address = $state("");
    let busy = $state(false);
    let error = $state("");

    $effect(() => {
        platform.server?.get().then((url) => (address ||= url ?? ""));
    });

    async function submit(event: SubmitEvent) {
        event.preventDefault();
        const url = normalizeServerUrl(address);
        error = url ? (validateServerUrl(url) ?? "") : "Enter the address of your server.";
        if (error) return;
        busy = true;
        try {
            error = (await checkServer(url)) ?? "";
            if (!error) await onconnect(url);
        } catch (e) {
            error = e instanceof Error ? e.message : "Failed to connect";
        } finally {
            busy = false;
        }
    }
</script>

<form class="grid gap-4" onsubmit={submit}>
    <Field id="server-url" label="Server address" type="url" inputmode="url" autocapitalize="none" autocorrect="off" spellcheck={false} placeholder="https://notes.example.com" bind:value={address} />
    {#if error}<FormMessage>{error}</FormMessage>{/if}
    <Button type="submit" disabled={busy || !address.trim()}>
        {#if busy}<Spinner class="mr-2" />{/if}Connect
    </Button>
</form>
