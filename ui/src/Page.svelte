<script lang="ts">
	import type { Snippet } from 'svelte';

	/** A page of the app itself, over the place where workspaces are shown. */
	type Props = { title: string; subtitle: string; actions?: Snippet; children: Snippet };
	let { title, subtitle, actions, children }: Props = $props();
</script>

<section aria-label={title}>
	<div class="column">
		<header>
			<div>
				<h1>{title}</h1>
				<p class="muted">{subtitle}</p>
			</div>
			{@render actions?.()}
		</header>
		{@render children()}
	</div>
</section>

<style>
	section { position: absolute; inset: 0; overflow: auto; }
	.column { display: flex; flex-direction: column; gap: var(--space-5); max-width: 960px; margin: 0 auto; padding: 44px var(--space-6); }
	header { display: flex; align-items: center; justify-content: space-between; gap: var(--space-4); }
</style>
