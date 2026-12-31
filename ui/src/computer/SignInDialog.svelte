<script lang="ts">
	import Alert from '#web/lib/ui/Alert.svelte';
	import Button from '#web/lib/ui/Button.svelte';
	import Dialog from '#web/lib/ui/Dialog.svelte';
	import Field from '#web/lib/ui/Field.svelte';
	import { messageOf, send, type Profile } from '../app.svelte.ts';
	import { profileName, programs } from './texts.ts';

	/** Waits while the user signs in to a profile in the browser. The app closes it. */
	type Props = { profile: Profile; link: string; error: string; onretry: () => void; onclose: () => void };
	let { profile, link, error, onretry, onclose }: Props = $props();
	let code = $state('');
	let sent = $state(false);
	let failure = $state<string>();

	async function run(path: string, body?: unknown) {
		failure = undefined;
		try {
			await send('POST', path, body);
			return true;
		} catch (problem) {
			failure = messageOf(problem);
			return false;
		}
	}
	async function submit(event: SubmitEvent) {
		event.preventDefault();
		sent = await run('computer/login/code', { code });
	}
	function retry() {
		sent = false;
		code = '';
		onretry();
	}
</script>

<Dialog title="Login {profileName(profile)}" {onclose}>
	{#if error}
		<Alert tone="danger" title="Login belum berhasil">{error}</Alert>
	{:else}
		<p role="status">{link ? 'Selesaikan login di browser. Halaman ini berubah sendiri setelah selesai.' : `Menyiapkan login ${programs[profile.provider]}.`}</p>
		{#if link}
			<div><Button icon="open_in_new" onclick={() => run('computer/login/open')}>{profile.provider === 'claude' ? 'Browser tidak terbuka? Buka di sini' : 'Buka browser lagi'}</Button></div>
			{#if profile.provider === 'claude'}
				<form id="kode" onsubmit={submit}>
					<Field label="Kode dari halaman login" hint={sent ? 'Kode sedang diperiksa' : 'Hanya kalau halamannya menampilkan kode'} bind:value={code} disabled={sent} maxlength={2000} autocomplete="off" spellcheck="false" />
				</form>
			{/if}
		{/if}
	{/if}
	{#if failure}<Alert tone="danger" title={failure} />{/if}
	{#snippet actions()}
		<Button kind="ghost" icon="close" onclick={onclose}>{error ? 'Tutup' : 'Batal'}</Button>
		{#if error}<Button kind="primary" icon="refresh" onclick={retry}>Coba lagi</Button>
		{:else if link && profile.provider === 'claude'}<Button kind="primary" type="submit" form="kode" icon="check" disabled={!code.trim()} busy={sent}>Kirim kode</Button>{/if}
	{/snippet}
</Dialog>
