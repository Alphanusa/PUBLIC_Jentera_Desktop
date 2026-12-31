<script lang="ts">
	import type { Snippet } from 'svelte';

	/** A page of the app itself, over the place where workspaces are shown. */
	type Props = { title: string; subtitle: string; children: Snippet };
	let { title, subtitle, children }: Props = $props();
</script>

<section aria-label={title}>
	<div class="column">
		<header>
			<h1>{title}</h1>
			<p class="muted">{subtitle}</p>
		</header>
		{@render children()}
	</div>
</section>

<style>
	section { position: absolute; inset: 0; overflow: auto; }
	.column { display: flex; flex-direction: column; gap: var(--space-5); max-width: 960px; padding: 44px var(--space-6); }
</style>
