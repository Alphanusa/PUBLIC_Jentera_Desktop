<script lang="ts">
	/** Shows what the app says is on. Unlike a checkbox, a click changes nothing by itself. */
	type Props = { label: string; name?: string; checked: boolean; disabled?: boolean; onclick: () => void };
	let { label, name = label, checked, disabled = false, onclick }: Props = $props();
</script>

<button type="button" role="switch" aria-checked={checked} aria-label={name} {disabled} {onclick}><span></span>{label}</button>

<style>
	button { display: inline-flex; align-items: center; gap: var(--space-2); padding: 0; border: 0; background: none; text-align: left; cursor: pointer; }
	span {
		flex: none;
		width: 36px;
		height: 20px;
		border: 1px solid var(--border);
		background: linear-gradient(var(--text-secondary) 0 0) 1px 50% / 16px 16px no-repeat var(--border);
	}
	[aria-checked='true'] span {
		border-color: var(--brand);
		background: linear-gradient(var(--brand) 0 0) 0 50% / 17px 18px no-repeat;
	}
	button:disabled { opacity: 0.5; cursor: not-allowed; }
</style>
