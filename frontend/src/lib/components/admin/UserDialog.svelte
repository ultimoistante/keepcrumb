<script lang="ts">
    import { createEventDispatcher } from "svelte";
    import { Button } from "$lib/components/ui/button";
    import { Checkbox } from "$lib/components/ui/checkbox";
    import * as Dialog from "$lib/components/ui/dialog";
    import { Label } from "$lib/components/ui/label";
    import { admin as adminApi, type User } from "$lib/api/client";
    import Field from "../app/Field.svelte";
    import FormMessage from "../app/FormMessage.svelte";
    import Spinner from "../app/Spinner.svelte";

    export let open = false;
    /** The user being edited; null creates a new one. */
    export let user: User | null = null;

    const dispatch = createEventDispatcher<{ close: void; saved: User }>();

    let username = "";
    let email = "";
    let password = "";
    let isAdmin: boolean | "indeterminate" = false;
    let error = "";
    let loading = false;
    let wasOpen = false;

    $: if (open !== wasOpen) {
        wasOpen = open;
        if (open) {
            username = user?.username ?? "";
            email = user?.email ?? "";
            password = "";
            isAdmin = user?.is_admin ?? false;
            error = "";
        }
    }

    async function submit() {
        error = "";
        loading = true;
        try {
            const base = { username: username.trim(), email: email.trim(), is_admin: isAdmin === true };
            const saved = user
                ? await adminApi.updateUser(user.id, password ? { ...base, password } : base)
                : await adminApi.createUser({ ...base, password });
            dispatch("saved", saved);
        } catch (e) {
            error = e instanceof Error ? e.message : user ? "Failed to update user" : "Failed to create user";
        } finally {
            loading = false;
        }
    }
</script>

<Dialog.Root {open} onOpenChange={(next) => !next && open && dispatch("close")} closeOnOutsideClick={false}>
    <Dialog.Content class="max-h-[94vh] w-[calc(100%-2rem)] max-w-md overflow-y-auto rounded-lg">
        <Dialog.Header>
            <Dialog.Title>{user ? `Edit user ${user.username}` : "New user"}</Dialog.Title>
        </Dialog.Header>
        <form class="grid gap-4" on:submit|preventDefault={submit}>
            <Field id="user-name" label="Username" autocomplete="off" required bind:value={username} />
            <Field id="user-email" label="Email" type="email" autocomplete="off" required bind:value={email} />
            <Field id="user-password" label={user ? "New password" : "Password"} type="password" autocomplete="new-password" required={!user} placeholder="min. 8 characters" hint={user ? "Leave blank to keep the current one." : ""} bind:value={password} />
            <div class="flex items-center gap-2">
                <Checkbox id="user-admin" bind:checked={isAdmin} />
                <Label for="user-admin">Admin user</Label>
            </div>
            {#if error}<FormMessage>{error}</FormMessage>{/if}
            <Dialog.Footer class="gap-2">
                <Button type="button" variant="outline" on:click={() => dispatch("close")}>Cancel</Button>
                <Button type="submit" disabled={loading}>
                    {#if loading}<Spinner class="mr-2" />{/if}
                    {user ? "Save changes" : "Create"}
                </Button>
            </Dialog.Footer>
        </form>
    </Dialog.Content>
</Dialog.Root>
