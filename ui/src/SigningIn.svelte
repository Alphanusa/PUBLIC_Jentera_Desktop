<script lang="ts">
	import Alert from '#web/lib/ui/Alert.svelte';
	import Button from '#web/lib/ui/Button.svelte';
	import Dialog from '#web/lib/ui/Dialog.svelte';
	import Icon from '#web/lib/ui/Icon.svelte';
	import { loginError, messageOf, send, type Workspace } from './app.svelte.ts';

	let { workspace, oncancel }: { workspace: Workspace; oncancel: () => void } = $props();
	let failure = $state<string>();

	async function again() {
		failure = undefined;
		try {
			await send('POST', `workspaces/${workspace.id}/login`);
		} catch (error) {
			failure = messageOf(error);
		}
	}
</script>

<Dialog title="Selesaikan login di browser" onclose={oncancel}>
	<p class="muted">Setelah login, kembali ke sini. Workspace {workspace.name} terbuka sendiri.</p>
	{#if failure || workspace.login_error}
		<Alert tone="warning" title={failure ?? loginError(workspace.login_error)} />
	{:else}
		<p class="waiting" role="status"><Icon name="hourglass_top" />Menunggu login di {workspace.host}</p>
	{/if}
	{#snippet actions()}
		<Button kind="ghost" icon="close" onclick={oncancel}>Batal</Button>
		<Button icon="open_in_new" onclick={again}>{workspace.login_error === 'no_access' ? 'Pakai akun lain' : 'Buka browser lagi'}</Button>
	{/snippet}
</Dialog>

<style>
	.waiting { display: flex; align-items: center; gap: var(--space-2); color: var(--warning); font: 600 12px/1.4 var(--font-sans); }
</style>
