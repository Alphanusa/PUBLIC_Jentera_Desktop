<script lang="ts">
	import Alert from '#web/lib/ui/Alert.svelte';
	import Button from '#web/lib/ui/Button.svelte';
	import Choice from '#web/lib/ui/Choice.svelte';
	import Dialog from '#web/lib/ui/Dialog.svelte';
	import Field from '#web/lib/ui/Field.svelte';
	import TextArea from '#web/lib/ui/TextArea.svelte';
	import Toggle from '#web/lib/ui/Toggle.svelte';
	import { messageOf, send, type Profile, type Workspace } from '../app.svelte.ts';
	import { profileName, programs } from './texts.ts';

	/**
	 * Without `profile` a new one is made. `allowed` are the workspaces that control this
	 * computer, and `missing` the programs that it does not have.
	 */
	type Props = { profile?: Profile; allowed: Workspace[]; missing: Profile['provider'][]; onclose: () => void; onadded: (id: string) => void };
	let { profile, allowed, missing, onclose, onadded }: Props = $props();

	const start = (() => profile)();
	let provider = $state<Profile['provider']>(start?.provider ?? 'claude');
	const ready = $derived(!missing.includes(provider));
	let name = $state(start?.name ?? '');
	let note = $state(start?.note ?? '');
	let askFirst = $state(start?.ask_first ?? false);
	let chosen = $state<Record<string, boolean>>(Object.fromEntries((start?.workspaces ?? []).map((id) => [id, true])));
	let busy = $state(false);
	let failure = $state<string>();

	async function save(event: SubmitEvent) {
		event.preventDefault();
		busy = true;
		failure = undefined;
		// A workspace that lost its access meanwhile keeps what was set for it.
		const workspaces = Object.keys(chosen).filter((id) => chosen[id]);
		try {
			const body = { provider, name, note, ask_first: askFirst, workspaces };
			const { id } = await send<{ id?: string }>(start ? 'PATCH' : 'POST', start ? `computer/profiles/${start.id}` : 'computer/profiles', body);
			onclose();
			if (id && ready) onadded(id);
		} catch (error) {
			failure = messageOf(error);
		} finally {
			busy = false;
		}
	}
</script>

<Dialog title={start ? `Atur ${profileName(start)}` : 'Tambah profil AI'} {onclose}>
	<form id="profil" class="stack" onsubmit={save}>
		{#if !start}
			<div class="two">
				{#each ['claude', 'codex'] as const as value (value)}
					<Choice name="program" {value} icon="smart_toy" label={programs[value]} bind:group={provider} />
				{/each}
			</div>
			{#if !ready}<Alert tone="warning" title="{programs[provider]} belum terpasang di komputer ini">Profilnya tetap bisa ditambah. Login bisa dilakukan setelah programnya terpasang.</Alert>{/if}
		{/if}
		{#if !start?.own}
			<Field label="Nama profil" hint="Misalnya Kantor atau Pribadi" bind:value={name} maxlength={50} autocomplete="off" spellcheck="false" required />
		{/if}
		<TextArea label="Catatan pemakaian" hint="Opsional. Dibaca kamu dan AI yang memimpin, misalnya: jangan sering dipakai." bind:value={note} maxlength={500} />
		<div>
			<Toggle label="Tanya dulu sebelum dipakai" bind:checked={askFirst} />
			<p class="caption">AI harus minta izinmu setiap kali mau memakai profil ini.</p>
		</div>
		<h3>Boleh dipakai</h3>
		{#each allowed as workspace (workspace.id)}
			<Toggle label={workspace.name} bind:checked={() => !!chosen[workspace.id], (on) => (chosen[workspace.id] = on)} />
		{:else}
			<p class="muted">Belum ada workspace yang boleh mengontrol komputer ini. Izinkan dulu di bagian atas halaman ini.</p>
		{/each}
		{#if start}<p class="caption">Mematikan workspace hanya mencegah sesi baru. Sesi yang berjalan tidak dihentikan.</p>
		{:else if ready}<p class="caption">Setelah ini, browser terbuka untuk login. Login bawaan komputer ini tidak berubah.</p>{/if}
	</form>
	{#if failure}<Alert tone="danger" title={failure} />{/if}
	{#snippet actions()}
		<Button kind="ghost" icon="close" onclick={onclose}>Batal</Button>
		<Button kind="primary" type="submit" form="profil" icon={start ? 'check' : ready ? 'login' : 'add'} {busy}>{start ? 'Simpan' : ready ? 'Tambah dan login' : 'Tambah'}</Button>
	{/snippet}
</Dialog>

<style>
	.two { display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: var(--space-3) var(--space-4); }
</style>
