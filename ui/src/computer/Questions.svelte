<script lang="ts">
	import Confirm from '../Confirm.svelte';
	import { send, type State } from '../app.svelte.ts';
	import Allow from './Allow.svelte';
	import type { Question } from './texts.ts';

	type Props = { question: Question; app: State; onclose: () => void };
	let { question, app, onclose }: Props = $props();

	const running = $derived((app.computer?.sessions ?? []).filter((s) => s.running));
	const workspace = $derived('workspace' in question ? app.workspaces.find((w) => w.id === question.workspace) : undefined);
	const editing = $derived(app.workspaces.reduce((sum, w) => sum + w.editing, 0));
	const lost = 'Kerja yang belum disimpan bisa hilang.';
</script>

{#if question.kind === 'allow' || question.kind === 'describe'}
	{#if workspace && app.computer}
		<Allow {workspace} computer={app.computer} system={app.system} describing={question.kind === 'describe'} {onclose} />
	{/if}
{:else if question.kind === 'forbid'}
	{#if workspace}
		{const count = $derived(running.filter((s) => s.workspace === workspace.id).length)}
		<Confirm title="Berhenti izinkan {workspace.name}?" label="Berhenti izinkan" icon="block" {onclose}
			onconfirm={() => send('DELETE', `computer/links/${workspace.id}`)}>
			{count > 0 ? `${count} sesi AI di komputer ini langsung berhenti. ${lost}` : `${workspace.name} tidak bisa membuka terminal atau file di komputer ini lagi.`}
		</Confirm>
	{/if}
{:else if question.kind === 'stop'}
	<Confirm title="Hentikan semua sesi?" label="Hentikan semua" icon="stop_circle" {onclose} onconfirm={() => send('DELETE', 'computer/sessions')}>
		{running.length} sesi AI di komputer ini langsung berhenti. {lost} Workspace yang diizinkan masih bisa membuka sesi baru.
	</Confirm>
{:else if question.kind === 'end'}
	{const session = $derived(question.session)}
	<Confirm title="Hentikan {session.name}?" label="Hentikan" icon="stop_circle" {onclose} onconfirm={() => send('POST', `computer/sessions/${session.id}/stop`)}>
		Terminal dan program di dalamnya langsung berhenti. {lost}
	</Confirm>
{:else}
	<Confirm title="Keluar dari Jentera?" label="Keluar" icon="logout" {onclose} onconfirm={() => send('POST', 'window', { action: 'quit' })}>
		{#if running.length}{running.length} sesi AI di komputer ini langsung berhenti. {lost}{/if}
		{#if editing}
			{editing} file dari server masih terbuka di editor. Simpan dulu di sana. Setelah aplikasi keluar, yang kamu simpan di editor
			tidak lagi sampai ke server.
		{/if}
	</Confirm>
{/if}
