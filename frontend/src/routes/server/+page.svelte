<script lang="ts">
    import AuthCard from "$lib/components/app/AuthCard.svelte";
    import ServerForm from "$lib/components/app/ServerForm.svelte";
    import { useServer } from "$lib/session";
    import { connection } from "$lib/startup";
</script>

<svelte:head>
    <title>Server — keepcrumb</title>
</svelte:head>

<AuthCard title="Your server" description="Enter the address of your Keepcrumb server.">
    <ServerForm onconnect={useServer} />
    {#if $connection === "ready"}
        <a href="/" class="text-center text-sm font-medium text-primary hover:underline">Cancel</a>
    {/if}
</AuthCard>
