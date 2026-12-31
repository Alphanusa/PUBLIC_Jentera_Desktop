<script lang="ts">
	import Alert from '#web/lib/ui/Alert.svelte';
	import Button from '#web/lib/ui/Button.svelte';
	import Dialog from '#web/lib/ui/Dialog.svelte';
	import Field from '#web/lib/ui/Field.svelte';
	import { Failure, messageOf, send, type Computer, type Workspace } from '../app.svelte.ts';
	import ProjectFolder from './ProjectFolder.svelte';
	import { warnings, type Risks } from './texts.ts';

	/** Allows a workspace to control this computer, or only changes how it appears there. */
	type Props = { workspace: Workspace; computer: Computer; system: string; describing: boolean; onclose: () => void };
	let { workspace, computer, system, describing, onclose }: Props = $props();
	// svelte-ignore state_referenced_locally
	let name = $state(computer.name);
	let description = $state('');
	let risks = $state<Risks>({ admin: false, docker: false });
	let busy = $state(true);
	let failure = $state<string>();
	/** The name of another entry in the workspace, which may be this computer from before. */
	let taken = $state<{ name: string; replaceable: boolean }>();
	// svelte-ignore state_referenced_locally
	const path = `computer/links/${workspace.id}`;

	void (async () => {
		try {
			({ name, description, ...risks } = await send<{ name: string; description: string } & Risks>('GET', path));
		} catch (error) {
			failure = messageOf(error);
		} finally {
			busy = false;
		}
	})();

	async function save(replace: boolean) {
		busy = true;
		failure = taken = undefined;
		try {
			await send(describing ? 'PATCH' : 'PUT', path, { name, description, replace });
			onclose();
		} catch (error) {
			if (error instanceof Failure && error.code === 'name_taken') taken = { name: name.trim(), replaceable: error.replaceable };
			else failure = messageOf(error);
		} finally {
			busy = false;
		}
	}
</script>

<Dialog title={describing ? 'Ubah nama dan deskripsi' : `Izinkan ${workspace.name} mengontrol komputer ini?`} {onclose}>
	{#if !describing}
		<Alert tone="warning" title="AI memakai akunmu di komputer ini">
			AI bisa membaca dan mengubah semua file akun itu, termasuk data browser, chat, dan login tersimpan.
		</Alert>
		{#each warnings(risks, system) as warning (warning.title)}
			<Alert tone="danger" title={warning.title}>{warning.text}</Alert>
		{/each}
	{/if}
	<form id="izinkan" class="stack" onsubmit={(e) => { e.preventDefault(); void save(false); }}>
		<Field label="Nama komputer" hint="Diambil dari nama komputer, boleh diganti" error={taken && `Nama itu sudah dipakai di ${workspace.name}. Pakai nama lain.`}
			bind:value={name} disabled={busy} maxlength={100} autocomplete="off" spellcheck="false" required />
		<Field label="Deskripsi (opsional)" hint="AI membacanya untuk tahu komputer ini buat apa. Jangan tulis password di sini."
			bind:value={description} disabled={busy} maxlength={500} autocomplete="off" />
	</form>
	{#if !describing}
		<div class="stack">
			<h3>Folder project</h3>
			<ProjectFolder {computer} />
		</div>
	{/if}
	{#if taken?.replaceable && taken.name === name.trim()}
		<Alert tone="info" title="Komputer ini pernah terdaftar?">
			{taken.name} di {workspace.name} sedang tidak tersambung. Kalau itu komputer yang sama, misalnya sebelum aplikasi dipasang ulang, pakai lagi pendaftarannya.
			<div><Button kind="ghost" icon="link" {busy} onclick={() => save(true)}>Ini komputer yang sama</Button></div>
		</Alert>
	{/if}
	{#if failure}<Alert tone="danger" title={failure} />{/if}
	{#snippet actions()}
		<Button kind="ghost" icon="close" onclick={onclose}>Batal</Button>
		<Button kind="primary" type="submit" form="izinkan" icon="check" {busy}>{describing ? 'Simpan' : 'Izinkan'}</Button>
	{/snippet}
</Dialog>
