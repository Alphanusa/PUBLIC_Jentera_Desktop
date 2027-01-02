<script lang="ts">
	import Alert from '#web/lib/ui/Alert.svelte';
	import Button from '#web/lib/ui/Button.svelte';
	import FileEditorChoice from './FileEditorChoice.svelte';
	import ProjectFolder from './computer/ProjectFolder.svelte';
	import Mark from './Mark.svelte';
	import Page from './Page.svelte';
	import Switch from './Switch.svelte';
	import { messageOf, send, type Settings, type State, type Workspace } from './app.svelte.ts';

	type Props = { app: State; onadd: () => void; onedit: (workspace: Workspace, removing: boolean) => void };
	let { app, onadd, onedit }: Props = $props();

	const servers = $derived(app.workspaces.filter((w) => w.host));
	type Choice = Exclude<keyof Settings, 'editor'>;
	const choices: { key: Choice; label: string }[] = [
		{ key: 'autostart', label: 'Jalan saat komputer menyala' },
		{ key: 'keep_running', label: 'Tetap jalan di tray saat jendela ditutup' },
		{ key: 'notifications', label: 'Beri tahu saat AI minta izin atau bertanya' },
		{ key: 'agent_done', label: 'Beri tahu saat AI selesai bekerja atau gagal' }
	];

	let failure = $state<string>();
	let checking = $state(false);
	let update = $state<{ version: string; newer: boolean }>();

	async function attempt(work: () => Promise<unknown>) {
		failure = undefined;
		try {
			await work();
		} catch (error) {
			failure = messageOf(error);
		}
	}
	const toggle = (key: Choice) => attempt(() => send('PUT', 'settings', { ...app.settings, [key]: !app.settings[key] }));
	async function check() {
		checking = true;
		await attempt(async () => (update = await send('POST', 'update')));
		checking = false;
	}
</script>

<Page title="Pengaturan aplikasi" subtitle="Hanya berlaku di komputer ini.">
	{#if failure}<Alert tone="danger" title={failure} />{/if}
	<div class="panel stack">
		<h2>Aplikasi</h2>
		{#each choices as { key, label } (key)}
			<Switch {label} checked={app.settings[key]} onclick={() => toggle(key)} />
		{/each}
	</div>
	{#if app.computer}
		<div class="panel stack">
			<h2>Folder project</h2>
			<ProjectFolder computer={app.computer} />
		</div>
	{/if}
	<div class="panel stack">
		<h2>Editor file</h2>
		<FileEditorChoice {app} />
	</div>
	<div class="panel stack">
		<h2>Workspace</h2>
		{#each servers as workspace (workspace.id)}
			<div class="line">
				<div class="about">
					<strong><Mark {workspace} />{workspace.name}</strong>
					<span class="muted small">{workspace.host}, {!workspace.signed_in ? 'belum login' : workspace.user ? `login sebagai ${workspace.user}` : 'sudah login'}</span>
				</div>
				<Button kind="ghost" icon="edit" aria-label="Ubah nama {workspace.name}" onclick={() => onedit(workspace, false)}>Ubah nama</Button>
				<Button kind="ghost" icon="delete" aria-label="Hapus {workspace.name}" onclick={() => onedit(workspace, true)}>Hapus</Button>
			</div>
		{/each}
		<div><Button icon="add" onclick={onadd}>Tambah workspace</Button></div>
	</div>
	<div class="panel line">
		<div class="about">
			<h2>Pembaruan</h2>
			<p class="muted" role="status">
				Versi {app.version}{update ? (update.newer ? `. Versi ${update.version} sudah ada.` : ', terbaru') : ''}
			</p>
		</div>
		{#if update?.newer}
			<Button kind="primary" icon="open_in_new" onclick={() => attempt(() => send('POST', 'update/open'))}>Buka halaman unduh</Button>
		{:else}
			<Button icon="refresh" busy={checking} onclick={check}>Cek pembaruan</Button>
		{/if}
	</div>
</Page>

<style>
	.stack > :global(button) { align-self: flex-start; }
	.line { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-3); }
	.about { flex: 1 1 240px; min-width: 0; overflow-wrap: anywhere; }
	strong { display: flex; align-items: center; gap: var(--space-2); font: 600 12px/1.4 var(--font-sans); }
	.small { font-size: 12px; line-height: 1.4; }
</style>
