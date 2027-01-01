<script lang="ts">
	import Alert from '#web/lib/ui/Alert.svelte';
	import Button from '#web/lib/ui/Button.svelte';
	import Dialog from '#web/lib/ui/Dialog.svelte';
	import Field from '#web/lib/ui/Field.svelte';
	import { app, messageOf, send, type Workspace } from './app.svelte.ts';

	type Props = { workspace: Workspace; removing: boolean; onclose: () => void };
	let { workspace, removing, onclose }: Props = $props();
	// svelte-ignore state_referenced_locally
	let name = $state(workspace.name);
	const running = $derived(app.state?.computer?.sessions.filter((s) => s.running && s.workspace === workspace.id).length ?? 0);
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

<Dialog title={removing ? `Hapus workspace ${workspace.name}?` : 'Ubah nama workspace'} tone={removing ? 'danger' : 'neutral'} {onclose}>
	<form id="ubah" onsubmit={run}>
		{#if removing}
			<p class="muted">
				Workspace ini hilang dari aplikasi{app.state?.computer ? ` dan komputer ini tidak bisa dikontrol dari ${workspace.name} lagi` : ''}.
				Data di {workspace.name} tidak terhapus.
				{#if running > 0}{running} sesi AI di komputer ini langsung berhenti.{/if}
				{#if workspace.editing > 0}{workspace.editing} file yang masih terbuka di editor tidak lagi tersimpan ke server.{/if}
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
