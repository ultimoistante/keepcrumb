<script lang="ts">
    import { platform } from "$platform";
    import { Button } from "$lib/components/ui/button";
    import * as Card from "$lib/components/ui/card";

    let address = $state("");
    $effect(() => {
        platform.server?.get().then((url) => (address = url ?? ""));
    });
</script>

<Card.Root>
    <Card.Header>
        <Card.Title role="heading" aria-level={2} class="text-lg font-semibold">Server</Card.Title>
        <Card.Description class="break-all">{address}</Card.Description>
    </Card.Header>
    <Card.Content>
        <Button variant="outline" href="/server">Change server</Button>
    </Card.Content>
</Card.Root>
