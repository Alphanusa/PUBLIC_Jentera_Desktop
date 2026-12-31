<script lang="ts">
	import Alert from '#web/lib/ui/Alert.svelte';
	import Button from '#web/lib/ui/Button.svelte';
	import Select from '#web/lib/ui/Select.svelte';
	import { messageOf, send, type State } from './app.svelte.ts';

	/** Which program on this computer opens files of servers. */
	let { app }: { app: State } = $props();
	let busy = $state(false);
	let failure = $state<string>();

	const chosen = $derived(app.settings.editor);
	const options = $derived([
		{ value: '', label: app.editors.length ? `Otomatis, sekarang ${app.editors[0].name}` : 'Otomatis, belum ada yang ditemukan' },
		...app.editors.map((e) => ({ value: e.path, label: e.name })),
		...(chosen && !app.editors.some((e) => e.path === chosen) ? [{ value: chosen, label: chosen }] : [])
	]);

	async function attempt(work: () => Promise<unknown>) {
		busy = true;
		failure = undefined;
		try {
			await work();
		} catch (error) {
			failure = messageOf(error);
		} finally {
			busy = false;
		}
	}
	const choose = (editor: string) => attempt(() => send('PUT', 'settings', { ...app.settings, editor }));
</script>

<div class="line">
	<div class="choice"><Select bare label="Editor untuk file di server" {options} disabled={busy} bind:value={() => chosen, (path) => void choose(path)} /></div>
	<Button icon="search" {busy} onclick={() => attempt(() => send('POST', 'editor'))}>Pilih program lain</Button>
</div>
<p class="muted small">
	Dipakai tombol "Buka di ..." di halaman File. Selama terbuka, salinan file ada di komputer ini, dan dihapus setelah kamu klik
	Selesai atau keluar dari aplikasi.
</p>
{#if failure}<Alert tone="danger" title={failure} />{/if}

<style>
	.line { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-3); }
	.choice { flex: 1 1 240px; min-width: 0; }
	.small { font-size: 12px; line-height: 1.4; }
</style>
