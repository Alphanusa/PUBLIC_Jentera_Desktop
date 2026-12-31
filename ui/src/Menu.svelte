<script lang="ts">
	import type { Snippet } from 'svelte';
	import Icon from '#web/lib/ui/Icon.svelte';
	import type { State, Workspace } from './app.svelte.ts';

	/** The menu beside the pages of the app itself, in the place and the style of the web app's. */
	type Props = { app: State; back: Workspace; onselect: (id: string) => void; children: Snippet };
	let { app, back, onselect, children }: Props = $props();
</script>

<div class="beside">
	<nav aria-label="Menu aplikasi">
		<button type="button" onclick={() => onselect(back.id)}><Icon name="arrow_back" /><span>Kembali ke {back.name}</span></button>
		{#if app.computer}
			<button type="button" aria-current={app.active === 'computer' ? 'page' : undefined} onclick={() => onselect('computer')}><Icon name="computer" />Komputer ini</button>
		{/if}
		<button type="button" aria-current={app.active === 'settings' ? 'page' : undefined} onclick={() => onselect('settings')}><Icon name="settings" />Pengaturan aplikasi</button>
	</nav>
	<div class="content">{@render children()}</div>
</div>

<style>
	.beside { position: absolute; inset: 0; display: flex; }
	.content { position: relative; flex: 1; min-width: 0; }
	nav {
		display: flex;
		flex: none;
		flex-direction: column;
		gap: var(--space-1);
		width: 240px;
		padding: var(--space-4) 0 56px;
		border-right: 1px solid var(--border);
		background: var(--surface);
	}
	button {
		display: flex;
		align-items: center;
		gap: var(--space-3);
		height: var(--control-md);
		padding: 0 var(--space-3);
		border: 0;
		border-left: 2px solid transparent;
		background: none;
		color: var(--text-secondary);
		font-weight: 500;
		text-align: left;
		white-space: nowrap;
		cursor: pointer;
	}
	span { overflow: hidden; text-overflow: ellipsis; }
	button:hover { background: var(--hover); }
	button[aria-current] { border-color: var(--brand); background: var(--brand-subtle); color: var(--text); }
	button[aria-current] :global(svg) { fill: var(--brand); }
	button:focus-visible { outline-offset: -2px; }
	@media (max-width: 800px) {
		.beside { flex-direction: column; }
		nav { flex-direction: row; width: auto; padding: 0; border-right: 0; border-bottom: 1px solid var(--border); }
		button { min-width: 0; border-width: 0 0 2px; border-bottom: 2px solid transparent; }
	}
</style>
