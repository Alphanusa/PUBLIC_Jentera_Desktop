<script lang="ts">
	import Alert from '#web/lib/ui/Alert.svelte';
	import Button from '#web/lib/ui/Button.svelte';
	import Dialog from '#web/lib/ui/Dialog.svelte';
	import Field from '#web/lib/ui/Field.svelte';
	import { messageOf, send, type Workspace } from './app.svelte.ts';

	type Props = { workspace: Workspace; removing: boolean; onclose: () => void };
	let { workspace, removing, onclose }: Props = $props();
	// svelte-ignore state_referenced_locally
	let name = $state(workspace.name);
	let busy = $state(false);
	let failure = $state<string>();

	async function run(event: SubmitEvent) {
		event.preventDefault();
		busy = true;
		failure = undefined;
		try {
			if (removing) await send('DELETE', `workspaces/${workspace.id}`);
			else await send('PATCH', `workspaces/${workspace.id}`, { name });
			onclose();
		} catch (error) {
			failure = messageOf(error);
		} finally {
			busy = false;
		}
	}
</script>

<Dialog title={removing ? `Hapus workspace ${workspace.name}?` : 'Ganti nama workspace'} onclose={onclose}>
	<form id="ubah" onsubmit={run}>
		{#if removing}
			<p class="muted">
				Aplikasi ini keluar dari {workspace.host} dan tabnya hilang. Server, sesi, dan data di Jentera itu tidak
				terhapus, jadi kamu bisa menambahkannya lagi.
			</p>
		{:else}
			<Field label="Nama workspace" hint="Hanya tampil di aplikasi ini" bind:value={name} maxlength={40} autocomplete="off" required />
		{/if}
	</form>
	{#if failure}<Alert tone="danger" title={failure} />{/if}
	{#snippet actions()}
		<Button kind="ghost" icon="close" onclick={onclose}>Batal</Button>
		<Button kind={removing ? 'danger' : 'primary'} type="submit" form="ubah" icon={removing ? 'delete' : 'check'} {busy}>
			{removing ? 'Hapus workspace' : 'Simpan'}
		</Button>
	{/snippet}
</Dialog>
