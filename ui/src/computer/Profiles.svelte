<script lang="ts">
	import { onMount } from 'svelte';
	import Alert from '#web/lib/ui/Alert.svelte';
	import Button from '#web/lib/ui/Button.svelte';
	import Menu, { type Item } from '#web/lib/ui/Menu.svelte';
	import Status from '#web/lib/ui/Status.svelte';
	import ToolButton from '#web/lib/ui/ToolButton.svelte';
	import Confirm from '../Confirm.svelte';
	import { messageOf, send, type Computer, type Profile, type Workspace } from '../app.svelte.ts';
	import ProfileDialog from './ProfileDialog.svelte';
	import SignInDialog from './SignInDialog.svelte';
	import { profileName, signedIn } from './texts.ts';

	/** The logins of Codex and Claude Code on this computer, and which workspace may use them. */
	let { computer, workspaces }: { computer: Computer; workspaces: Workspace[] } = $props();

	const profiles = $derived(computer.profiles);
	const allowed = $derived(workspaces.filter((w) => computer.links.some((l) => l.workspace === w.id && l.allowed)));
	const linkOf = (id: string) => computer.links.find((l) => l.workspace === id);
	/** An older Jentera never asks for the profiles, and only a connected one could have. */
	const old = $derived(allowed.filter((w) => linkOf(w.id)?.status === 'connected' && !linkOf(w.id)?.profiles));
	const without = $derived(allowed.filter((w) => !old.includes(w) && !profiles.some((p) => p.workspaces.includes(w.id))));
	const missing = $derived(profiles.filter((p) => p.login?.installed === false).map((p) => p.provider));
	const names = (list: Workspace[]) => list.map((w) => w.name).join(', ');

	let dialog = $state<{ kind: 'edit' | 'delete'; profile?: Profile }>();
	const onclose = () => (dialog = undefined);
	const signing = $derived(computer.signing_in);
	const signer = $derived(profiles.find((p) => p.id === signing?.profile));
	let failure = $state<string>();
	let busy = $state(false);

	async function run(method: string, path: string, body?: unknown) {
		failure = undefined;
		busy = true;
		try {
			await send(method, path, body);
		} catch (error) {
			failure = messageOf(error);
		} finally {
			busy = false;
		}
	}
	const check = () => run('POST', 'computer/logins');
	onMount(() => void check());

	function move(from: number, by: 1 | -1) {
		const order = profiles.map((p) => p.id);
		void run('PUT', 'computer/profiles', { order: order.with(from, order[from + by]).with(from + by, order[from]) });
	}
	const signIn = (id: string) => run('POST', `computer/profiles/${id}/login`);
	const cancel = () => run('DELETE', 'computer/login').then(check);
	const items = (profile: Profile): Item[] => [
		...(profile.login?.status === 'logged_in' ? [{ label: 'Ganti login', icon: 'login', onclick: () => void signIn(profile.id) } as const] : []),
		{ label: 'Hapus', icon: 'delete', danger: true, onclick: () => (dialog = { kind: 'delete', profile }) }
	];
</script>

<section class="panel" aria-label="Profil AI">
	<div class="head">
		<h2>Profil AI</h2>
		<div class="actions">
			<Button kind="ghost" icon="refresh" busy={computer.checking} onclick={check}>Cek login</Button>
			<Button icon="add" onclick={() => (dialog = { kind: 'edit' })}>Tambah profil</Button>
		</div>
	</div>
	<p class="muted small">Akun Codex dan Claude Code di komputer ini. Yang teratas dipakai lebih dulu, dan setiap workspace hanya bisa memakai yang kamu izinkan.</p>
	{#if failure}<Alert tone="danger" title={failure} />{/if}
	{#if without.length > 0}
		<Alert tone="info" title="{names(without)} belum bisa memakai AI di komputer ini">Klik Atur di sebuah profil, lalu nyalakan workspace yang boleh memakainya.</Alert>
	{/if}
	{#if old.length > 0}
		<Alert tone="warning" title="Jentera di {names(old)} perlu diperbarui">Sampai itu dilakukan, ia tetap memakai login bawaan dan tidak mengikuti pengaturan di sini.</Alert>
	{/if}
	<ol>
		{#each profiles as profile, i (profile.id)}
			{const name = $derived(profileName(profile))}
			{const look = $derived(signedIn(profile))}
			{const users = $derived(workspaces.filter((w) => profile.workspaces.includes(w.id)))}
			<li>
				<span class="mono muted">{i + 1}</span>
				<div class="about">
					<span class="name">{name}</span>
					<Status tone={look.tone} icon={look.icon}>{look.label}</Status>
					{#if profile.ask_first}<span class="small">AI tanya dulu sebelum memakainya</span>{/if}
					{#if profile.note}<span class="small">{profile.note}</span>{/if}
					<span class="muted small">{users.length > 0 ? `Boleh dipakai ${names(users)}` : 'Belum boleh dipakai workspace mana pun'}</span>
				</div>
				{#if !profile.own && profile.login?.installed !== false && profile.login?.status !== 'logged_in'}
					<Button icon="login" aria-label="Login {name}" onclick={() => signIn(profile.id)}>Login</Button>
				{/if}
				<Button kind="ghost" icon="tune" aria-label="Atur {name}" onclick={() => (dialog = { kind: 'edit', profile })}>Atur</Button>
				<span class="order">
					<ToolButton icon="arrow_upward" label="Naikkan {name}" disabled={i === 0 || busy} onclick={() => move(i, -1)} />
					<ToolButton icon="arrow_downward" label="Turunkan {name}" disabled={i === profiles.length - 1 || busy} onclick={() => move(i, 1)} />
					{#if !profile.own}<Menu label={name} items={items(profile)} />{/if}
				</span>
			</li>
		{/each}
	</ol>
</section>

{#if dialog?.kind === 'edit'}
	<ProfileDialog profile={dialog.profile} {allowed} {missing} {onclose} onadded={signIn} />
{:else if dialog?.profile}
	{const profile = $derived(dialog.profile)}
	<Confirm title="Hapus {profileName(profile)}?" label="Hapus profil" icon="delete" {onclose} onconfirm={() => send('DELETE', `computer/profiles/${profile.id}`)}>
		Login-nya ikut dihapus dari komputer ini. Akunnya sendiri tidak berubah, dan login bawaan tidak tersentuh.
	</Confirm>
{:else if signing && signer}
	{#key signing.profile}
		<SignInDialog profile={signer} link={signing.link} error={signing.error} onretry={() => signIn(signer.id)} onclose={cancel} />
	{/key}
{/if}

<style>
	.panel { display: flex; flex-direction: column; gap: var(--space-3); padding: var(--space-5) var(--space-6); }
	.head { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: var(--space-3); }
	.actions, .order { display: flex; align-items: center; }
	.actions { gap: var(--space-2); }
	ol { padding: 0; list-style: none; }
	li { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-4); padding: var(--space-4) 0; }
	li + li { border-top: 1px solid var(--border); }
	li:last-child { padding-bottom: 0; }
	.about { display: flex; flex: 1 1 280px; flex-direction: column; gap: var(--space-1); min-width: 0; overflow-wrap: anywhere; }
	.name { font-weight: 500; }
	.small { font-size: 12px; line-height: 1.4; }
	/* As wide with a menu as without one, so the buttons of all rows line up. */
	.order { width: calc(3 * var(--control-md)); }
	.order :global(button:disabled) { opacity: 0.3; cursor: default; }
</style>
