<script lang="ts">
	import Alert from '#web/lib/ui/Alert.svelte';
	import Button from '#web/lib/ui/Button.svelte';
	import { messageOf, send, type Computer } from '../app.svelte.ts';

	/** Where AI puts its work on this computer, with a button to choose another place. */
	let { computer }: { computer: Computer } = $props();
	let busy = $state(false);
	let failure = $state<string>();

	async function pick() {
		busy = true;
		failure = undefined;
		try {
			await send('POST', 'computer/project-folder');
		} catch (error) {
			failure = messageOf(error);
		} finally {
			busy = false;
		}
	}
</script>

<div class="line">
	<code>{computer.project_folder}</code>
	<Button icon="folder_open" {busy} onclick={pick}>Pilih folder</Button>
</div>
<p class="muted small">AI menaruh pekerjaannya di sini, satu folder per project, untuk semua workspace. Folder lama tidak ikut dipindah.</p>
{#if computer.in_onedrive}
	<Alert tone="warning" title="Folder ini disinkronkan OneDrive">
		OneDrive bisa mengunci file saat AI bekerja dan mengunggah semua isinya, termasuk repo. Lebih aman pilih folder di luar OneDrive.
	</Alert>
{/if}
{#if failure}<Alert tone="danger" title={failure} />{/if}

<style>
	.line { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-3); }
	code { flex: 1 1 200px; min-width: 0; overflow-wrap: anywhere; }
	.small { font-size: 12px; line-height: 1.4; }
</style>
