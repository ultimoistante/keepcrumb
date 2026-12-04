<script lang="ts">
    import UserPlus from "@lucide/svelte/icons/user-plus";
    import { onMount } from "svelte";
    import { toast } from "svelte-sonner";
    import { goto } from "$app/navigation";
    import UserActions from "$lib/components/admin/UserActions.svelte";
    import UserDialog from "$lib/components/admin/UserDialog.svelte";
    import AppShell from "$lib/components/app/AppShell.svelte";
    import ConfirmDialog from "$lib/components/app/ConfirmDialog.svelte";
    import FormMessage from "$lib/components/app/FormMessage.svelte";
    import Spinner from "$lib/components/app/Spinner.svelte";
    import { Badge } from "$lib/components/ui/badge";
    import { Button } from "$lib/components/ui/button";
    import * as Card from "$lib/components/ui/card";
    import { Switch } from "$lib/components/ui/switch";
    import * as Table from "$lib/components/ui/table";
    import { admin as adminApi, type User } from "$lib/api/client";
    import { currentUser } from "$lib/stores/auth";

    let selfRegistration = $state(false);
    let srLoading = $state(false);
    let srError = $state("");

    let users: User[] = $state([]);
    let loading = $state(true);
    let error = $state("");

    let dialogOpen = $state(false);
    let editingUser: User | null = $state(null);

    let deletingUser: User | null = $state(null);
    let deleteLoading = $state(false);
    let deleteError = $state("");

    function fmtDate(iso: string): string {
        return new Date(iso).toLocaleDateString(undefined, { day: "numeric", month: "short", year: "numeric" });
    }

    onMount(async () => {
        if (!$currentUser?.is_admin) {
            goto("/");
            return;
        }
        await Promise.all([loadUsers(), loadSettings()]);
    });

    async function loadSettings() {
        try {
            const s = await adminApi.getSettings();
            selfRegistration = s.allow_self_registration;
        } catch {
            // non-fatal
        }
    }

    async function setSelfRegistration(next: boolean) {
        const previous = selfRegistration;
        selfRegistration = next;
        srError = "";
        srLoading = true;
        try {
            selfRegistration = (await adminApi.setSelfRegistration(next)).allow_self_registration;
        } catch (e) {
            selfRegistration = previous;
            srError = e instanceof Error ? e.message : "Failed to update setting";
        } finally {
            srLoading = false;
        }
    }

    async function loadUsers() {
        loading = true;
        error = "";
        try {
            users = await adminApi.listUsers();
        } catch (e) {
            error = e instanceof Error ? e.message : "Failed to load users";
        } finally {
            loading = false;
        }
    }

    function openDialog(user: User | null) {
        editingUser = user;
        dialogOpen = true;
    }

    function saved(user: User) {
        const known = users.some((u) => u.id === user.id);
        users = known ? users.map((u) => (u.id === user.id ? user : u)) : [...users, user];
        dialogOpen = false;
        toast.success(known ? "User updated" : "User created");
    }

    function askDelete(user: User) {
        deletingUser = user;
        deleteError = "";
    }

    async function confirmDelete() {
        if (!deletingUser) return;
        const id = deletingUser.id;
        deleteLoading = true;
        deleteError = "";
        try {
            await adminApi.deleteUser(id);
            users = users.filter((u) => u.id !== id);
            deletingUser = null;
            toast.success("User deleted");
        } catch (e) {
            deleteError = e instanceof Error ? e.message : "Failed to delete user";
        } finally {
            deleteLoading = false;
        }
    }
</script>

<svelte:head>
    <title>Users — keepcrumb</title>
</svelte:head>

<AppShell title="Users">
    <div class="mx-auto grid max-w-4xl gap-4">
        <Card.Root class="flex-row items-center justify-between gap-4 p-4">
            <div>
                <label for="self-registration" class="text-sm font-semibold">Allow self-registration</label>
                <p class="mt-0.5 text-sm text-muted-foreground">When enabled, anyone can create an account on the login page.</p>
                {#if srError}<p class="mt-1 text-sm text-destructive" role="alert">{srError}</p>{/if}
            </div>
            <Switch id="self-registration" checked={selfRegistration} disabled={srLoading} onCheckedChange={setSelfRegistration} />
        </Card.Root>

        <div class="flex justify-end">
            <Button onclick={() => openDialog(null)}><UserPlus class="mr-2 h-4 w-4" />Add user</Button>
        </div>

        {#if loading}
            <div class="flex justify-center py-16"><Spinner class="h-8 w-8 text-primary" /></div>
        {:else if error}
            <FormMessage>{error}</FormMessage>
        {:else if users.length === 0}
            <p class="p-10 text-center text-sm text-muted-foreground">No users found.</p>
        {:else}
            <Card.Root class="hidden py-0 md:flex">
                <Table.Root>
                    <Table.Header>
                        <Table.Row>
                            <Table.Head>Username</Table.Head>
                            <Table.Head>Email</Table.Head>
                            <Table.Head>Role</Table.Head>
                            <Table.Head>Created</Table.Head>
                            <Table.Head class="text-right">Actions</Table.Head>
                        </Table.Row>
                    </Table.Header>
                    <Table.Body>
                        {#each users as u (u.id)}
                            <Table.Row>
                                <Table.Cell class="font-medium">
                                    {u.username}
                                    {#if u.id === $currentUser?.id}<Badge variant="outline" class="ml-1">you</Badge>{/if}
                                </Table.Cell>
                                <Table.Cell class="break-all">{u.email}</Table.Cell>
                                <Table.Cell><Badge variant={u.is_admin ? "default" : "secondary"}>{u.is_admin ? "Admin" : "User"}</Badge></Table.Cell>
                                <Table.Cell class="whitespace-nowrap text-muted-foreground">{fmtDate(u.created_at)}</Table.Cell>
                                <Table.Cell><UserActions username={u.username} isSelf={u.id === $currentUser?.id} onedit={() => openDialog(u)} ondelete={() => askDelete(u)} /></Table.Cell>
                            </Table.Row>
                        {/each}
                    </Table.Body>
                </Table.Root>
            </Card.Root>

            <ul class="grid gap-3 md:hidden">
                {#each users as u (u.id)}
                    <li>
                        <Card.Root class="flex-row items-start gap-2 p-4">
                            <div class="grid min-w-0 flex-1 gap-1">
                                <p class="truncate font-semibold">{u.username}</p>
                                <p class="truncate text-sm text-muted-foreground">{u.email}</p>
                                <p class="flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground">
                                    <Badge variant={u.is_admin ? "default" : "secondary"}>{u.is_admin ? "Admin" : "User"}</Badge>
                                    {#if u.id === $currentUser?.id}<Badge variant="outline">you</Badge>{/if}
                                    <span>{fmtDate(u.created_at)}</span>
                                </p>
                            </div>
                            <UserActions username={u.username} isSelf={u.id === $currentUser?.id} onedit={() => openDialog(u)} ondelete={() => askDelete(u)} />
                        </Card.Root>
                    </li>
                {/each}
            </ul>
        {/if}
    </div>
</AppShell>

<UserDialog open={dialogOpen} user={editingUser} onclose={() => (dialogOpen = false)} onsaved={saved} />
<ConfirmDialog
    open={deletingUser !== null}
    title="Delete user?"
    description={`All notes and attachments of “${deletingUser?.username ?? ""}” will be permanently removed.`}
    confirmLabel="Delete user"
    busy={deleteLoading}
    error={deleteError}
    onconfirm={confirmDelete}
    oncancel={() => (deletingUser = null)}
/>
