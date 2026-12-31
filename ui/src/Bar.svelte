<script lang="ts">
	import Icon from '#web/lib/ui/Icon.svelte';
	import Glyph from './Glyph.svelte';
	import { send, type State } from './app.svelte.ts';
	import { moves } from './native.ts';

	let { app, onselect }: { app: State; onselect: (id: string) => void } = $props();

	const act = (action: string) => void send('POST', 'window', { action });
	const own = $derived(app.system !== 'darwin');
	const sessions = $derived(app.computer?.sessions.filter((s) => s.running).length ?? 0);
	/** The settings are a page of "Komputer ini", where there is one. */
	const onComputer = $derived(app.active === 'computer' || app.active === 'settings');
</script>

<!-- A double click on the free part maximises, as on every title bar. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<header
	{@attach moves}
	ondblclick={(e) => { if (!(e.target as Element).closest('button')) act('maximise'); }}
>
	<span class="space"></span>
	{#if app.computer}
		<button class="computer" type="button" aria-current={onComputer ? 'page' : undefined} onclick={() => onselect('computer')}>
			<Icon name="computer" />Komputer ini
			{#if sessions > 0 && !onComputer}<span class="count">{sessions} sesi AI</span>{/if}
		</button>
	{:else}
		<button class="plain" type="button" aria-label="Pengaturan aplikasi" title="Pengaturan aplikasi" aria-pressed={onComputer} onclick={() => onselect('settings')}><Icon name="settings" size={20} /></button>
	{/if}
	{#if own}
		<div class="controls">
			<button class="plain" type="button" aria-label="Kecilkan" title="Kecilkan" onclick={() => act('minimise')}><Glyph name="minimize" size={20} /></button>
			<button class="plain" type="button" aria-label={app.maximised ? 'Kembalikan ukuran' : 'Penuhi layar'} title={app.maximised ? 'Kembalikan ukuran' : 'Penuhi layar'} onclick={() => act('maximise')}>
				<Glyph name={app.maximised ? 'filter_none' : 'crop_square'} size={app.maximised ? 16 : 20} />
			</button>
			<button class="plain close" type="button" aria-label="Tutup jendela" title="Tutup jendela" onclick={() => act('close')}><Icon name="close" size={20} /></button>
		</div>
	{/if}
</header>

<style>
	header {
		display: flex;
		align-items: stretch;
		height: 48px;
		border-bottom: 1px solid var(--border);
		background: var(--bg);
	}
	.computer {
		display: flex;
		align-items: center;
		flex: none;
		gap: 10px;
		padding: 0 var(--space-4);
		border: 0;
		border-top: 1px solid transparent;
		background: none;
		color: var(--text-secondary);
		font-weight: 500;
		cursor: pointer;
	}
	.computer:hover { background: var(--hover); }
	.computer[aria-current] { border-color: var(--text); background: var(--surface); color: var(--text); }
	.computer:focus-visible, .plain:focus-visible { outline-offset: -2px; }
	.count { color: var(--success); font: 600 12px/1.4 var(--font-sans); }
	.space { flex: 1; }
	.plain {
		display: grid;
		flex: none;
		place-items: center;
		width: 40px;
		border: 0;
		background: none;
		color: var(--text-secondary);
		cursor: pointer;
	}
	.plain:hover, .plain[aria-pressed='true'] { background: var(--hover); }
	.controls { display: flex; }
	.controls .plain { width: 46px; }
	.close:hover { background: var(--danger); color: var(--bg); }
</style>
