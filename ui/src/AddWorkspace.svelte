<script lang="ts">
	import Alert from '#web/lib/ui/Alert.svelte';
	import Button from '#web/lib/ui/Button.svelte';
	import Dialog from '#web/lib/ui/Dialog.svelte';
	import Field from '#web/lib/ui/Field.svelte';
	import Glyph from './Glyph.svelte';
	import { messageOf, send } from './app.svelte.ts';

	let { onclose }: { onclose: () => void } = $props();
	let address = $state('');
	let name = $state('');
	let busy = $state(false);
	let failure = $state<string>();

	async function add(event: SubmitEvent) {
		event.preventDefault();
		busy = true;
		failure = undefined;
		try {
			await send('POST', 'workspaces', { address, name });
			onclose();
		} catch (error) {
			failure = messageOf(error);
		} finally {
			busy = false;
		}
	}
</script>

<Dialog title="Tambah workspace" {onclose}>
	<p class="muted">Sambungkan ke Jentera kantor atau server Jentera milikmu. Data tiap workspace terpisah.</p>
	<form id="tambah" class="stack" onsubmit={add}>
		<Field label="Alamat Jentera" hint="Minta ke admin kalau belum tahu" bind:value={address}
			placeholder="https://jentera.contoh.id" autocomplete="off" spellcheck="false" inputmode="url" required />
		<Field label="Nama workspace" hint="Tampil di tab, boleh diganti" bind:value={name}
			placeholder="Kantor" maxlength={40} autocomplete="off" required />
	</form>
	{#if failure}<Alert tone="danger" title={failure} />{/if}
	{#snippet actions()}
		<Button kind="ghost" icon="close" onclick={onclose}>Batal</Button>
		<Button kind="primary" type="submit" form="tambah" {busy}><Glyph name="open_in_new" />Login lewat browser</Button>
	{/snippet}
</Dialog>
