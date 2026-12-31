<script lang="ts">
	import Alert from '#web/lib/ui/Alert.svelte';
	import Button from '#web/lib/ui/Button.svelte';
	import Icon from '#web/lib/ui/Icon.svelte';
	import Glyph from '../Glyph.svelte';
	import Page from '../Page.svelte';
	import Switch from '../Switch.svelte';
	import { messageOf, send, type Computer, type LocalSession, type State } from '../app.svelte.ts';
	import Profiles from './Profiles.svelte';
	import TerminalPage from './TerminalPage.svelte';
	import { controller, since, standing, work, type Question } from './texts.ts';

	type Props = { app: State; computer: Computer; onask: (question: Question) => void; onadd: () => void };
	let { app, computer, onask, onadd }: Props = $props();

	const servers = $derived(app.workspaces.filter((w) => w.host));
	const running = $derived(computer.sessions.filter((s) => s.running));
	const allowed = $derived(computer.links.some((l) => l.allowed));
	const nameOf = (id: string) => app.workspaces.find((w) => w.id === id)?.name ?? 'workspace lain';

	let opened = $state<string>();
	const session = $derived(computer.sessions.find((s) => s.id === opened));
	let failure = $state<string>();

	async function run(path: string) {
		failure = undefined;
		try {
			await send('POST', path);
			return true;
		} catch (error) {
			failure = messageOf(error);
			return false;
		}
	}
	async function take(s: LocalSession) {
		if (await run(`computer/sessions/${s.id}/take`)) opened = s.id;
	}
</script>

{#if session}
	{#key session.id}
		<TerminalPage {session} workspace={nameOf(session.workspace)} onback={() => (opened = undefined)} />
	{/key}
{:else}
	<Page title="Komputer ini" subtitle="Pilih workspace mana yang boleh menjalankan AI di komputer ini.">
		{#snippet actions()}
			<Button kind="ghost" icon="settings" onclick={() => send('POST', 'active', { id: 'settings' })}>Pengaturan aplikasi</Button>
		{/snippet}

		{#if computer.problem}<Alert tone="danger" title="Komputer ini belum bisa dikontrol">{computer.problem}</Alert>{/if}
		{#if failure}<Alert tone="danger" title={failure} />{/if}

		{#if servers.length === 0}
			<div class="panel empty">
				<Icon name="link" size={32} />
				<h2>Belum ada workspace Jentera</h2>
				<p class="muted">Tambah workspace dan login dulu, lalu pilih izinnya di sini.</p>
				<Button kind="primary" icon="add" onclick={onadd}>Tambah workspace</Button>
			</div>
		{:else}
			<div class="panel">
				<h2>Yang boleh mengontrol komputer ini</h2>
				<ul>
					{#each servers as workspace (workspace.id)}
						{const link = $derived(computer.links.find((l) => l.workspace === workspace.id))}
						{const now = $derived(standing(workspace, link, running.filter((s) => s.workspace === workspace.id).length))}
						<li>
							<div class="about">
								<strong><span class="square" style:background="var(--workspace-{workspace.color})"></span>{workspace.name}</strong>
								{#if now.title}<span class={['title', now.tone]}><Icon name={now.icon ?? 'info'} size={16} />{now.title}</span>{/if}
								<span class="muted small">{now.text}</span>
							</div>
							{#if now.action === 'login'}
								<Button icon="open_in_new" onclick={() => run(`workspaces/${workspace.id}/login`)}>Login lewat browser</Button>
							{:else if now.action === 'reconnect'}
								<Button icon="refresh" onclick={() => run(`computer/links/${workspace.id}/reconnect`)}>Sambungkan sekarang</Button>
							{:else if link?.allowed && workspace.signed_in}
								<Button kind="ghost" icon="edit" onclick={() => onask({ kind: 'describe', workspace: workspace.id })}>Ubah nama dan deskripsi</Button>
							{/if}
							<Switch
								label="Izinkan"
								name="Izinkan {workspace.name}"
								checked={!!link?.allowed}
								disabled={!link?.allowed && (!workspace.signed_in || !!computer.problem)}
								onclick={() => onask({ kind: link?.allowed ? 'forbid' : 'allow', workspace: workspace.id })}
							/>
						</li>
					{/each}
				</ul>
			</div>
		{/if}

		{#if servers.length > 0}<Profiles {computer} workspaces={servers} />{/if}

		{#if running.length > 0}
			<div class="panel">
				<div class="head">
					<h2>Sesi AI di komputer ini</h2>
					<Button icon="stop_circle" onclick={() => onask({ kind: 'stop' })}>Hentikan semua</Button>
				</div>
				<ul>
					{#each running as s (s.id)}
						<li>
							<div class="about">
								<span class="name">{s.name}</span>
								<span class="muted small">{work(s)}</span>
								<span class={['title', s.local ? 'mine' : 'success']}>
									<Icon name={s.local ? 'person' : 'smart_toy'} size={16} />{controller(s, nameOf(s.workspace))}, sejak {since(s.started_at)}
								</span>
							</div>
							<Button icon="terminal" aria-label="Buka {s.name}" onclick={() => (opened = s.id)}>Buka</Button>
							{#if s.local}
								<Button icon="smart_toy" aria-label="Kembalikan {s.name}" onclick={() => run(`computer/sessions/${s.id}/release`)}>Kembalikan</Button>
							{:else}
								<Button icon="front_hand" aria-label="Ambil alih {s.name}" onclick={() => take(s)}>Ambil alih</Button>
							{/if}
							<Button aria-label="Hentikan {s.name}" onclick={() => onask({ kind: 'end', session: s })}><Glyph name="stop" />Hentikan</Button>
						</li>
					{/each}
				</ul>
			</div>
		{:else if servers.length > 0 && !allowed}
			<p class="muted">Mau mengontrol komputer lain? Buka tab {servers[0].name}, lalu menu Server.</p>
		{/if}
	</Page>
{/if}

<style>
	.panel { padding: var(--space-5) var(--space-6); }
	.empty { display: grid; justify-items: center; gap: var(--space-3); padding: 48px var(--space-6); text-align: center; }
	.head { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); }
	ul { padding: 0; list-style: none; }
	li { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-3); padding: var(--space-4) 0; }
	li + li { border-top: 1px solid var(--border); }
	li:last-child { padding-bottom: 0; }
	.about { display: flex; flex: 1 1 280px; flex-direction: column; gap: var(--space-1); min-width: 0; overflow-wrap: anywhere; }
	strong { display: flex; align-items: center; gap: var(--space-2); font: 600 12px/1.4 var(--font-sans); }
	.square { flex: none; width: 10px; height: 10px; }
	.name { font-weight: 500; }
	.small { font-size: 12px; line-height: 1.4; }
	.title { display: flex; align-items: center; gap: var(--space-1); font: 600 12px/1.4 var(--font-sans); }
	.warning { color: var(--warning); }
	.danger { color: var(--danger); }
	.success { color: var(--success); }
	.mine { color: var(--brand); }
</style>
