<script lang="ts">
	import Glyph from './Glyph.svelte';
	import type { Workspace } from './app.svelte.ts';

	/** The picture of a workspace: its first letter, or a house for the one on this computer. */
	let { workspace }: { workspace: Workspace } = $props();
</script>

<span style:--color="var(--workspace-{workspace.color})" aria-hidden="true">
	{#if workspace.host}{[...workspace.name][0].toUpperCase()}{:else}<Glyph name="home" size={16} />{/if}
</span>

<style>
	span {
		display: grid;
		flex: none;
		place-items: center;
		width: 24px;
		height: 24px;
		background: color-mix(in srgb, var(--color) 18%, transparent);
		color: var(--color);
		font: 600 13px/1 var(--font-sans);
	}
</style>
