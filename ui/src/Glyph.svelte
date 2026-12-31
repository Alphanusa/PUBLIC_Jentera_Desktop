<script lang="ts" module>
	// Icons that the web app does not have, from the same set.
	import crop_square from '@material-symbols/svg-300/sharp/crop_square.svg?raw';
	import filter_none from '@material-symbols/svg-300/sharp/filter_none.svg?raw';
	import home from '@material-symbols/svg-300/sharp/home.svg?raw';
	import minimize from '@material-symbols/svg-300/sharp/minimize.svg?raw';
	import stop from '@material-symbols/svg-300/sharp/stop.svg?raw';
	import unfold_more from '@material-symbols/svg-300/sharp/unfold_more.svg?raw';

	const glyphs = { crop_square, filter_none, home, minimize, stop, unfold_more };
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
