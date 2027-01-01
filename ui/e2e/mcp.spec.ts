import { spawn, type ChildProcess } from 'node:child_process';
import { createInterface } from 'node:readline';
import { program } from './build.ts';
import { type App, expect, test } from './app.ts';

type Answer = { result?: { tools?: unknown[]; isError?: boolean; content?: { text: string }[] }; error?: { message: string } };

/** An AI app that starts Jentera for MCP, as `claude mcp add` tells it to. */
class AIApp {
	#process: ChildProcess;
	#answers = new Map<number, Answer>();
	#last = 0;

	constructor(app: App) {
		this.#process = spawn(program, ['mcp'], { env: { ...process.env, JENTERA_DATA: app.dir }, stdio: ['pipe', 'pipe', 'ignore'] });
		createInterface({ input: this.#process.stdout! }).on('line', (line) => {
			const answer = JSON.parse(line);
			this.#answers.set(answer.id, answer);
		});
	}

	#send(message: object) {
		this.#process.stdin!.write(`${JSON.stringify({ jsonrpc: '2.0', ...message })}\n`);
	}

	async ask(method: string, params: object = {}): Promise<Answer> {
		const id = ++this.#last;
		this.#send({ id, method, params });
		await expect.poll(() => this.#answers.has(id), { message: `an answer to ${method}` }).toBe(true);
		return this.#answers.get(id)!;
	}

	async start(name: string) {
		const answer = await this.ask('initialize', { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name, version: '1' } });
		this.#send({ method: 'notifications/initialized' });
		return answer;
	}

	async use(name: string, input: object = {}) {
		const { result } = await this.ask('tools/call', { name, arguments: input });
		return { failed: !!result!.isError, text: result!.content!.map((part) => part.text).join('\n') };
	}

	get code() {
		return this.#process.exitCode;
	}
}

test('an AI app on this computer uses Lokal once the user allows it', async ({ app }) => {
	const { page } = app;
	const lokal = page.frameLocator('[title="Workspace Lokal"]');
	const shot = (name: string) => process.env.SHOTS && page.screenshot({ path: `${process.env.SHOTS}/${name}.png` });
	await expect(lokal.getByRole('heading', { name: 'Dashboard' })).toBeVisible();

	const ai = new AIApp(app);
	expect((await ai.start('claude-code')).error).toBeUndefined();
	expect((await ai.ask('tools/list')).result!.tools!.length).toBeGreaterThan(30);
	expect(await ai.use('list_servers')).toMatchObject({ failed: true, text: expect.stringContaining('waiting_for_user') });

	await expect(lokal.getByRole('heading', { name: 'claude-code mau mengakses Jentera' })).toBeVisible();
	expect(await app.said('notifikasi')).toBe('Aplikasi AI ingin memakai Jentera');
	expect(app.lines).toContain('jendela');
	await shot('mcp-1-tanya');
	await lokal.getByRole('radio', { name: 'Semua server' }).check();
	await lokal.getByRole('button', { name: 'Izinkan', exact: true }).click();
	await expect(lokal.getByRole('heading', { name: 'Koneksi', exact: true })).toBeVisible();
	await expect(lokal.getByText('claude-code').first()).toBeVisible();
	await expect(lokal.getByText(/claude mcp add jentera-lokal -- ".*headless" mcp/)).toBeVisible();
	await shot('mcp-2-tersambung');
	expect(await ai.use('list_servers')).toMatchObject({ failed: false });
	expect(await ai.use('register_controller', { label: 'Uji' })).toMatchObject({ failed: false });

	app.tray('keluar');
	await expect.poll(() => ai.code).not.toBeNull();
	const late = new AIApp(app);
	expect((await late.start('claude-code')).error!.message).toContain('tidak terbuka');
	await expect.poll(() => late.code).toBe(1);
});
