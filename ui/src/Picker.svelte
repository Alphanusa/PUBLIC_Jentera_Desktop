<script lang="ts">
	import Icon from '#web/lib/ui/Icon.svelte';
	import Glyph from './Glyph.svelte';
	import Mark from './Mark.svelte';
	import type { State, Workspace } from './app.svelte.ts';

	type Props = {
		app: State;
		/** The workspace that is open, or that was open before a page of the app itself. */
		shown: Workspace;
		/** Whether the page of the workspace has a dialog open, which goes over everything else. */
		covered: boolean;
		onadd: () => void;
		onselect: (id: string) => void;
	};
	let { app, shown, covered, onadd, onselect }: Props = $props();

	const id = $props.id();
	let button: HTMLButtonElement;
	let menu: HTMLElement;
	let open = $state(false);

	/** Requests that no open page shows. */
	const elsewhere = $derived(app.workspaces.reduce((sum, w) => (w.id === app.active ? sum : sum + w.pending), 0));

	/** What to know about a workspace before opening it. */
	function standing(w: Workspace): { text: string; tone?: 'warning' | 'danger' } | undefined {
		if (w.host && !w.signed_in) return { text: 'Belum login' };
		if (w.problem) return { text: w.host ? 'Versi tidak cocok' : 'Tidak bisa dibuka', tone: 'warning' };
		if (w.host && !w.connected) return { text: 'Terputus', tone: 'danger' };
		if (w.pending > 0) return { text: `${w.pending} izin menunggu`, tone: 'warning' };
	}

	function place(event: ToggleEvent) {
		if (event.newState !== 'open') return;
		const { left, top, bottom } = button.getBoundingClientRect();
		const up = top > innerHeight / 2;
		menu.style.left = `${left + 8}px`;
		menu.style.top = up ? 'auto' : `${bottom + 8}px`;
		menu.style.bottom = up ? `${innerHeight - top + 8}px` : 'auto';
	}
	function toggled(event: ToggleEvent) {
		open = event.newState === 'open';
		if (open) menu.querySelector<HTMLElement>('[aria-checked=true]')?.focus();
	}
	function run(action: () => void) {
		menu.hidePopover();
		action();
	}
	/** Arrow keys move through the list, as in every menu. */
	function keys(event: KeyboardEvent) {
		const items = [...menu.querySelectorAll<HTMLElement>('button')];
		const at = items.indexOf(document.activeElement as HTMLElement);
		const next = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: items.length - 1 }[event.key];
		if (next === undefined) return;
		event.preventDefault();
		items.at(next % items.length)?.focus();
	}
</script>

<!-- A click on the page of a workspace is a click in another document, which closes no popover here. -->
<svelte:window onblur={() => menu.hidePopover()} />

<button
	bind:this={button}
	class={['picker', { covered, mac: app.system === 'darwin' }]}
	type="button"
	inert={covered}
	popovertarget={id}
	aria-haspopup="menu"
	aria-expanded={open}
	aria-label="Workspace {shown.name}"
	title={elsewhere > 0 ? `${elsewhere} izin menunggu di workspace lain` : undefined}
>
	<Mark workspace={shown} />
	<span class="name">{shown.name}</span>
	{#if elsewhere > 0}<span class="waiting"></span>{/if}
	<Glyph name="unfold_more" size={20} />
</button>

<div {id} bind:this={menu} class="menu" popover role="menu" aria-label="Workspace" tabindex="-1" onbeforetoggle={place} ontoggle={toggled} onkeydown={keys}>
	{#each app.workspaces as workspace (workspace.id)}
		{const now = $derived(standing(workspace))}
		<button
			type="button"
			role="menuitemradio"
			aria-checked={workspace.id === shown.id}
			title={workspace.problem || workspace.host || 'Hanya di komputer ini'}
			onclick={() => run(() => onselect(workspace.id))}
		>
			<Mark {workspace} />
			<span class="about">
				<span class="name">{workspace.name}</span>
				{#if now}<span class={['state', now.tone]}>{now.text}</span>{/if}
			</span>
			{#if workspace.id === shown.id}<span class="check"><Icon name="check" /></span>{/if}
		</button>
	{/each}
	<hr />
	<button type="button" role="menuitem" onclick={() => run(onadd)}>
		<span class="add"><Icon name="add" /></span>
		<span class="name">Tambah workspace</span>
	</button>
</div>

<style>
	button {
		display: flex;
		align-items: center;
		gap: var(--space-3);
		border: 0;
		background: none;
		color: var(--text);
		font-weight: 500;
		text-align: left;
		cursor: pointer;
	}
	button:hover { background: var(--hover); }
	button:focus-visible { outline-offset: -2px; }
	/* At the foot of the web app's menu, which leaves this much room (see bridge.js). */
	.picker {
		position: fixed;
		bottom: 0;
		left: 0;
		width: 240px;
		height: 56px;
		padding: 0 var(--space-3);
		border: solid var(--border);
		border-width: 1px 1px 0 0;
		background: var(--surface);
	}
	/* The hover colour lets through what is below it. */
	.picker:hover, .picker[aria-expanded='true'] { background: linear-gradient(var(--hover), var(--hover)), var(--surface); }
	/* The same shade as behind the dialogs of the web app. */
	.covered::after { position: absolute; inset: -1px -1px 0 0; background: #0a1418b8; content: ''; }
	/* A dialog in the middle of the page would reach under it. */
	@media (max-width: 1100px) { .covered { visibility: hidden; } }
	/* There the menu of the web app is a bar at the bottom. */
	@media (max-width: 800px) {
		.picker { top: 0; bottom: auto; height: 47px; border-width: 0 1px 0 0; background: none; }
		.mac { left: 84px; }
	}
	.name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.add { display: grid; flex: none; place-items: center; width: 24px; color: var(--text-secondary); }
	.waiting { flex: none; width: 8px; height: 8px; border-radius: 50%; background: var(--warning); }

	.menu {
		inset: auto;
		width: 224px;
		max-height: calc(100vh - 128px);
		margin: 0;
		padding: 0;
		overflow-y: auto;
		border: 1px solid var(--border);
		background: var(--surface);
		color: var(--text);
	}
	.menu button { width: 100%; height: 48px; padding: 0 var(--space-3); }
	.about { display: flex; flex: 1; flex-direction: column; min-width: 0; }
	.about .name { flex: none; }
	.state { color: var(--text-secondary); font: 400 12px/1.4 var(--font-sans); }
	.state.warning { color: var(--warning); }
	.state.danger { color: var(--danger); }
	.check { display: inline-flex; flex: none; color: var(--brand); }
	hr { margin: 0; border: 0; border-top: 1px solid var(--border); }
</style>
