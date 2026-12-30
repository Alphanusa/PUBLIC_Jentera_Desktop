<script lang="ts">
	import Icon from '#web/lib/ui/Icon.svelte';
	import Glyph from './Glyph.svelte';
	import { send, type State, type Workspace } from './app.svelte.ts';
	import { moves } from './native.ts';

	type Props = {
		app: State;
		onadd: () => void;
		onselect: (id: string) => void;
		onedit: (workspace: Workspace, removing: boolean) => void;
	};
	let { app, onadd, onselect, onedit }: Props = $props();

	let menu = $state<{ workspace: Workspace; x: number }>();
	let popover = $state<HTMLElement>();

	function openMenu(event: MouseEvent, workspace: Workspace) {
		event.preventDefault();
		// The Local workspace is always there under its own name.
		if (workspace.id === 'local') return;
		menu = { workspace, x: (event.currentTarget as HTMLElement).offsetLeft };
		popover?.showPopover();
	}
	function choose(removing: boolean) {
		popover?.hidePopover();
		if (menu) onedit(menu.workspace, removing);
	}

	/** Arrow keys move between tabs, as in every tab list. */
	function keys(event: KeyboardEvent) {
		const step = { ArrowRight: 1, ArrowLeft: -1 }[event.key];
		if (!step) return;
		const { workspaces } = app;
		const at = workspaces.findIndex((w) => w.id === reachable);
		const next = workspaces[(at + step + workspaces.length) % workspaces.length];
		onselect(next.id);
		document.getElementById(`tab-${next.id}`)?.focus();
	}
	const act = (action: string) => void send('POST', 'window', { action });
	const own = $derived(app.system !== 'darwin');
	/** The tab that the keyboard reaches: the active one, or the first when another page is open. */
	const reachable = $derived(app.workspaces.some((w) => w.id === app.active) ? app.active : app.workspaces[0]?.id);
	/** The settings are a page of the computer tab, where there is one. */
	const onComputer = $derived(app.active === 'computer' || app.active === 'settings');
</script>

<!-- A double click on the free part maximises, as on every title bar. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<header
	class={{ mac: !own }}
	{@attach moves}
	ondblclick={(e) => { if (!(e.target as Element).closest('button')) act('maximise'); }}
>
	<div class="tabs" role="tablist" aria-label="Workspace" tabindex="-1" onkeydown={keys}>
		{#each app.workspaces as workspace (workspace.id)}
			<button
				id="tab-{workspace.id}"
				class={['tab', { active: workspace.id === app.active }]}
				type="button"
				role="tab"
				aria-selected={workspace.id === app.active}
				tabindex={workspace.id === reachable ? 0 : -1}
				title={workspace.host || 'Hanya di komputer ini'}
				style:--color="var(--workspace-{workspace.color})"
				onclick={() => onselect(workspace.id)}
				oncontextmenu={(e) => openMenu(e, workspace)}
			>
				<span class="square"></span>
				<span class="name">{workspace.name}</span>
				{#if workspace.pending > 0}
					<span class="count">{workspace.pending} izin</span>
				{:else if workspace.problem || (workspace.signed_in && !workspace.connected && workspace.host)}
					<span class="off" role="img" aria-label="Terputus" title={workspace.problem || 'Menyambung ulang'}><Icon name="cloud_off" size={16} /></span>
				{/if}
			</button>
		{/each}
	</div>
	<button class="plain" type="button" aria-label="Tambah workspace" title="Tambah workspace" onclick={onadd}><Icon name="add" size={20} /></button>
	<span class="space"></span>
	{#if app.computer}
		<div class="tabs own" role="tablist" aria-label="Komputer">
			<button class={['tab', { active: onComputer }]} type="button" role="tab" aria-selected={onComputer} onclick={() => onselect('computer')}>
				<Icon name="computer" /><span class="name">Komputer ini</span>
			</button>
		</div>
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

<div bind:this={popover} class="menu panel" popover role="menu" style:left="{menu?.x ?? 0}px">
	<button type="button" role="menuitem" onclick={() => choose(false)}><Icon name="edit" />Ubah nama</button>
	<button type="button" role="menuitem" onclick={() => choose(true)}><Icon name="delete" />Hapus workspace</button>
</div>

<style>
	header {
		display: flex;
		align-items: stretch;
		height: 48px;
		padding-left: var(--space-4);
		border-bottom: 1px solid var(--border);
		background: var(--bg);
	}
	/* Room for the window buttons that macOS draws itself. */
	.mac { padding-left: 84px; }
	.tabs { display: flex; min-width: 0; overflow-x: auto; scrollbar-width: none; }
	.tab {
		display: flex;
		align-items: center;
		gap: 10px;
		flex: 0 1 auto;
		min-width: 72px;
		max-width: 240px;
		padding: 0 var(--space-4);
		border: 0;
		border-top: 1px solid transparent;
		background: none;
		color: var(--text-secondary);
		font-weight: 500;
		white-space: nowrap;
		cursor: pointer;
	}
	.tab:hover { background: var(--hover); }
	.tab.active { border-color: var(--color); background: var(--surface); color: var(--text); }
	.tab:focus-visible, .plain:focus-visible { outline-offset: -2px; }
	.own { flex: none; --color: var(--text); }
	.square { flex: none; width: 10px; height: 10px; background: var(--color); }
	.name { overflow: hidden; text-overflow: ellipsis; }
	.count { color: var(--warning); font: 600 12px/1.4 var(--font-sans); }
	.off { display: inline-flex; color: var(--warning); }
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
	.menu { inset: 48px auto auto; margin: 0; padding: var(--space-1) 0; color: var(--text); }
	.menu button {
		display: flex;
		align-items: center;
		gap: var(--space-3);
		width: 100%;
		min-height: var(--control-md);
		padding: 0 var(--space-4);
		border: 0;
		background: none;
		cursor: pointer;
	}
	.menu button:hover { background: var(--hover); }
</style>
