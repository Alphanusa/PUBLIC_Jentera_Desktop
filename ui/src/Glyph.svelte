<script lang="ts" module>
	// Icons that the web app does not have, from the same set.
	import crop_square from '@material-symbols/svg-300/sharp/crop_square.svg?raw';
	import filter_none from '@material-symbols/svg-300/sharp/filter_none.svg?raw';
	import minimize from '@material-symbols/svg-300/sharp/minimize.svg?raw';
	import open_in_new from '@material-symbols/svg-300/sharp/open_in_new.svg?raw';
	import cloud_off from '@material-symbols/svg-300/sharp/cloud_off.svg?raw';

	const glyphs = { crop_square, filter_none, minimize, open_in_new, cloud_off };
</script>

<script lang="ts">
	let { name, size = 18 }: { name: keyof typeof glyphs; size?: number } = $props();
</script>

<!-- The markup comes from the icon package at build time, never from data. -->
<span aria-hidden="true" style:width="{size}px" style:height="{size}px">{@html glyphs[name]}</span>

<style>
	span { display: inline-flex; flex: none; }
	span :global(svg) { width: 100%; height: 100%; fill: currentColor; }
</style>
