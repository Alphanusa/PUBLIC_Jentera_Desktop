<script lang="ts">
	import Terminal from '#web/lib/terminal/Terminal.svelte';
	import Alert from '#web/lib/ui/Alert.svelte';
	import Button from '#web/lib/ui/Button.svelte';
	import Icon from '#web/lib/ui/Icon.svelte';
	import { messageOf, send, type LocalSession } from '../app.svelte.ts';
	import { controller, work } from './texts.ts';

	type Props = { session: LocalSession; workspace: string; onback: () => void };
	let { session, workspace, onback }: Props = $props();
	// svelte-ignore state_referenced_locally
	const path = `computer/sessions/${session.id}`;

	/** The terminal measures its font once, and nothing on the other pages has loaded it. */
	const font = document.fonts.load("13px 'Kode Mono Variable'").catch(() => undefined);
	let screen = $state.raw<ReturnType<typeof Terminal>>();
	let socket: WebSocket | undefined;
	let failure = $state<string>();
	let busy = $state(false);
	const mine = $derived(session.running && session.local);

	$effect(() => {
		const target = screen;
		if (!target) return;
		let again: ReturnType<typeof setTimeout>;
		let ended = false;
		function connect() {
			target!.reset();
			// Output from before this moment is a replay.
			let present: bigint | undefined;
			socket = new WebSocket(`ws://${location.host}/api/${path}/terminal`);
			socket.binaryType = 'arraybuffer';
			socket.onmessage = ({ data }: MessageEvent<string | ArrayBuffer>) => {
				if (typeof data === 'string') return void (ended = true);
				const head = new DataView(data);
				present ??= head.getBigUint64(8);
				target!.write(new Uint8Array(data, 16), head.getBigUint64(0) < present);
			};
			socket.onclose = ({ code }) => {
				if (!ended && code !== 4404) again = setTimeout(connect, 1000);
			};
		}
		connect();
		return () => {
			clearTimeout(again);
			ended = true;
			socket?.close();
		};
	});
	$effect(() => {
		if (mine) screen?.focus();
	});

	const typing = new TextEncoder();
	function tell(message: string | Uint8Array<ArrayBuffer>) {
		if (socket?.readyState === WebSocket.OPEN) socket.send(message);
	}
	async function run(action: 'take' | 'release' | 'interrupt') {
		busy = true;
		failure = undefined;
		try {
			await send('POST', `${path}/${action}`);
			// The button took the focus from the terminal.
			if (mine) screen?.focus();
		} catch (error) {
			failure = messageOf(error);
		} finally {
			busy = false;
		}
	}
</script>

<section aria-label={session.name}>
	<header>
		<Button kind="ghost" icon="arrow_back" onclick={onback}>Komputer ini</Button>
		<div class="about">
			<h1>{session.name}</h1>
			<p class="caption">{[work(session), `dari ${workspace}`].filter(Boolean).join(', ')}</p>
		</div>
		{#if session.running}
			<span class={['holder', { mine }]}><Icon name={mine ? 'person' : 'smart_toy'} size={16} />{controller(session, workspace)}</span>
		{/if}
	</header>
	<div class="screen">
		{#await font then}
			<Terminal
				bind:this={screen}
				canType={mine}
				remote={{ cols: session.cols, rows: session.rows }}
				label="Terminal {session.name}"
				oninput={(data) => tell(typing.encode(data))}
				onresize={(size) => tell(JSON.stringify(size))}
			/>
		{/await}
	</div>
	{#if failure}<Alert tone="danger" title={failure} />{/if}
	<footer>
		<div class="state" role="status">
			{#if !session.running}
				<h3>Terminal sudah berakhir</h3>
				<p class="caption">Layar terakhirnya masih bisa kamu baca</p>
			{:else if mine}
				<h3>Kamu memegang kendali</h3>
				<p class="caption">AI tidak bisa mengetik di sini sampai kamu mengembalikannya</p>
			{:else}
				<h3>Kamu sedang mengamati</h3>
				<p class="caption">Ketikan kamu belum masuk ke terminal</p>
			{/if}
		</div>
		{#if session.running}
			<Button icon="stop_circle" {busy} onclick={() => run('interrupt')}>Interrupt</Button>
			{#if mine}
				<Button icon="smart_toy" {busy} onclick={() => run('release')}>Kembalikan ke {workspace}</Button>
			{:else}
				<Button kind="primary" icon="front_hand" {busy} onclick={() => run('take')}>Ambil alih</Button>
			{/if}
		{/if}
	</footer>
</section>

<style>
	section { position: absolute; inset: 0; display: flex; flex-direction: column; background: var(--bg); }
	header, footer { display: flex; align-items: center; gap: var(--space-3); padding: var(--space-3) var(--space-4); background: var(--surface); }
	header { border-bottom: 1px solid var(--border); }
	footer { border-top: 1px solid var(--border); flex-wrap: wrap; }
	.screen { display: flex; flex: 1; min-height: 0; }
	.about { flex: 1; min-width: 0; overflow-wrap: anywhere; }
	h1 { font: 600 14px/1.5 var(--font-sans); letter-spacing: 0; }
	.state { flex: 1 1 200px; }
	.holder { display: inline-flex; align-items: center; gap: 6px; padding: 6px 10px; border: 1px solid var(--brand); background: var(--brand-subtle); color: var(--brand); font: 600 12px/1.4 var(--font-sans); }
	.holder.mine { border-color: var(--inverse); background: var(--inverse); color: var(--text-inverse); }
</style>
