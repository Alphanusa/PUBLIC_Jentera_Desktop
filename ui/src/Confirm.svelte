<script lang="ts">
	import type { Snippet } from 'svelte';
	import Alert from '#web/lib/ui/Alert.svelte';
	import Button from '#web/lib/ui/Button.svelte';
	import Dialog from '#web/lib/ui/Dialog.svelte';
	import type { IconName } from '#web/lib/ui/icons.ts';
	import { messageOf } from './app.svelte.ts';

	type Props = {
		title: string;
		label: string;
		icon: IconName;
		/** The dialog closes when this succeeds, and shows the error when it does not. */
		onconfirm: () => Promise<unknown>;
		onclose: () => void;
		children: Snippet;
	};
	let { title, label, icon, onconfirm, onclose, children }: Props = $props();
	let busy = $state(false);
	let failure = $state<string>();

	async function confirm() {
		busy = true;
		failure = undefined;
		try {
			await onconfirm();
			onclose();
		} catch (error) {
			failure = messageOf(error);
		} finally {
			busy = false;
		}
	}
</script>

<Dialog {title} tone="danger" {onclose}>
	<p class="muted">{@render children()}</p>
	{#if failure}<Alert tone="danger" title={failure} />{/if}
	{#snippet actions()}
		<Button kind="ghost" icon="close" onclick={onclose}>Batal</Button>
		<Button kind="danger" {icon} {busy} onclick={confirm}>{label}</Button>
	{/snippet}
</Dialog>
