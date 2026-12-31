<script lang="ts">
	import { tick, untrack } from 'svelte';
	import { SvelteMap, SvelteSet } from 'svelte/reactivity';
	import Alert from '#web/lib/ui/Alert.svelte';
	import AddWorkspace from './AddWorkspace.svelte';
	import Bar from './Bar.svelte';
	import EditWorkspace from './EditWorkspace.svelte';
	import Menu from './Menu.svelte';
	import Picker from './Picker.svelte';
	import SigningIn from './SigningIn.svelte';
	import ComputerPage from './computer/ComputerPage.svelte';
	import Questions from './computer/Questions.svelte';
	import SettingsPage from './SettingsPage.svelte';
	import { app, listen, send, type Order, type Workspace } from './app.svelte.ts';
	import type { Question } from './computer/texts.ts';
	import { resize, type Edge } from './native.ts';

	let dialog = $state<'add' | { workspace: Workspace; removing: boolean }>();
	let question = $state<Question>();

	/** The first address of every workspace that was opened. Its page stays, with its terminals. */
	const opened = new SvelteMap<string, string>();
	/** The frames of the pages that have loaded. */
	const frames = new Map<string, HTMLIFrameElement>();
	/** The workspaces whose page has a dialog open. */
	const covered = new SvelteSet<string>();
	/** Orders for pages that have not loaded yet. */
	const waiting = new Map<string, string>();

	const current = $derived(app.state?.workspaces.find((w) => w.id === app.state?.active));
	/** The workspace to go back to from a page of the app itself. */
	let last = $state('local');
	$effect.pre(() => {
		if (current) last = current.id;
	});
	const shown = $derived(app.state?.workspaces.find((w) => w.id === last) ?? app.state?.workspaces[0]);
	const theme = $derived(app.state?.theme);

	$effect(() => listen(obey));
	$effect(() => {
		if (current && !opened.has(current.id)) opened.set(current.id, `${current.origin}/`);
	});
	$effect(() => {
		const known = new Set(app.state?.workspaces.map((w) => w.id));
		for (const id of opened.keys()) {
			if (known.has(id)) continue;
			opened.delete(id);
			frames.delete(id);
			covered.delete(id);
		}
	});
	$effect(() => {
		const mode = theme;
		untrack(() => frames.forEach((_, id) => tell(id, 'theme', mode)));
	});

	function tell(id: string, type: string, value: unknown) {
		const origin = app.state?.workspaces.find((w) => w.id === id)?.origin;
		if (origin) frames.get(id)?.contentWindow?.postMessage({ type, value }, origin);
	}
	function obey({ workspace, path, dialog: asked }: Order) {
		if (asked) {
			dialog = undefined;
			question = { kind: asked, workspace };
			return;
		}
		if (frames.has(workspace)) tell(workspace, 'open', path);
		else waiting.set(workspace, path);
	}
	/** Hears from the pages of the workspaces, through gateway/bridge.js. */
	function heard({ source, data }: MessageEvent) {
		for (const [id, frame] of frames) {
			if (frame.contentWindow !== source || data?.type !== 'dialog') continue;
			if (data.value) covered.add(id);
			else covered.delete(id);
		}
	}
	function ready(id: string, frame: HTMLIFrameElement) {
		frames.set(id, frame);
		covered.delete(id);
		tell(id, 'theme', theme);
		const path = waiting.get(id);
		waiting.delete(id);
		if (path) tell(id, 'open', path);
	}
	/** Choosing "Komputer ini" again leaves the terminal that is open there. */
	let visits = $state(0);
	async function select(id: string) {
		if (id === 'computer') visits++;
		await send('POST', 'active', { id });
		await tick();
		frames.get(id)?.focus();
	}
	const cancelLogin = (id: string) => void send('DELETE', `workspaces/${id}/login`);
	const edges: Edge[] = ['n', 'e', 's', 'w', 'ne', 'nw', 'se', 'sw'];
</script>

<svelte:window onmessage={heard} />

{#if app.state && shown}
	<div class="window">
		<Bar app={app.state} onselect={select} />
		<main class="aurora">
			{#each app.state.workspaces as workspace (workspace.id)}
				{#if opened.has(workspace.id)}
					<iframe
						src={opened.get(workspace.id)}
						onload={(event) => ready(workspace.id, event.currentTarget as HTMLIFrameElement)}
						title="Workspace {workspace.name}"
						class={{ hidden: workspace !== current || !!workspace.problem }}
						allow="clipboard-read; clipboard-write; fullscreen"
					></iframe>
				{/if}
				{#if workspace === current && workspace.problem}
					<div class="problem"><Alert tone="warning" title="Workspace {workspace.name} belum bisa dibuka">{workspace.problem}</Alert></div>
				{/if}
			{/each}
			{#if app.state.active === 'computer' && app.state.computer}
				<Menu app={app.state} back={shown} onselect={select}>
					{#key visits}
						<ComputerPage app={app.state} computer={app.state.computer} onask={(q) => (question = q)} onadd={() => (dialog = 'add')} />
					{/key}
				</Menu>
			{:else if app.state.active === 'settings'}
				<Menu app={app.state} back={shown} onselect={select}>
					<SettingsPage app={app.state} onadd={() => (dialog = 'add')} onedit={(workspace, removing) => (dialog = { workspace, removing })} />
				</Menu>
			{/if}
		</main>
		<Picker app={app.state} {shown} covered={!!current && covered.has(current.id)} onadd={() => (dialog = 'add')} onselect={select} />
		{#if app.state.system !== 'darwin' && !app.state.maximised}
			{#each edges as edge (edge)}
				<!-- svelte-ignore a11y_no_static_element_interactions -->
				<div class="edge {edge}" style:cursor="{edge}-resize" onmousedown={(e) => { if (e.button === 0) { e.preventDefault(); resize(edge); } }}></div>
			{/each}
		{/if}
	</div>

	{#if app.state.adding}
		<SigningIn workspace={app.state.adding} oncancel={() => void send('DELETE', 'adding')} />
	{:else if current?.signing_in}
		<SigningIn workspace={current} oncancel={() => cancelLogin(current.id)} />
	{:else if dialog === 'add'}
		<AddWorkspace onclose={() => (dialog = undefined)} />
	{:else if dialog}
		<EditWorkspace {...dialog} onclose={() => (dialog = undefined)} />
	{:else if question}
		<Questions {question} app={app.state} onclose={() => (question = undefined)} />
	{/if}
{/if}

<style>
	.window { display: flex; flex-direction: column; height: 100%; }
	main { position: relative; flex: 1; min-height: 0; }
	iframe { position: absolute; inset: 0; width: 100%; height: 100%; border: 0; }
	/* Not display: none, which would make open terminals think they have no room at all. */
	.hidden { visibility: hidden; }
	.problem { max-width: 560px; margin: 15vh auto 0; padding: 0 var(--space-4); }

	/* The system draws no frame to grab, and the pages below would take the mouse. */
	.edge { position: fixed; z-index: 1; }
	.n, .s { left: 0; right: 0; height: 4px; }
	.e, .w { top: 0; bottom: 0; width: 4px; }
	.n, .ne, .nw { top: 0; }
	.s, .se, .sw { bottom: 0; }
	.e, .ne, .se { right: 0; }
	.w, .nw, .sw { left: 0; }
	.ne, .nw, .se, .sw { width: 10px; height: 10px; z-index: 2; }
</style>
