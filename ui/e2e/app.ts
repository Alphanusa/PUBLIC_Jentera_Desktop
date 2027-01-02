import { execFileSync, spawn, type ChildProcess } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createInterface } from 'node:readline';
import { expect, test as base, type Page } from '@playwright/test';
import { program } from './build.ts';

export const jentera = process.env.JENTERA_API ?? 'http://localhost:8080';

/** One run of the app, with its own data. */
export class App {
	readonly dir = mkdtempSync(join(tmpdir(), 'jentera-uji-'));
	readonly lines: string[] = [];
	page!: Page;
	#process: ChildProcess;

	constructor(env: Record<string, string> = {}) {
		this.#process = spawn(program, { env: { ...process.env, JENTERA_DATA: this.dir, ...env }, stdio: ['pipe', 'pipe', 'inherit'] });
		createInterface({ input: this.#process.stdout! }).on('line', (line) => this.lines.push(line));
	}

	/** The rest of the newest line that starts with a word, once there is one. */
	async said(word: string): Promise<string> {
		const find = () => this.lines.findLast((line) => line.split(' ')[0] === word);
		await expect.poll(find, { message: `the app said "${word}"` }).toBeTruthy();
		return find()!.slice(word.length + 1);
	}

	/** Does what the tray does. */
	tray(command: string) {
		this.#process.stdin!.write(`${command}\n`);
	}

	get running() {
		return this.#process.exitCode === null;
	}

	stop() {
		this.#process.kill();
		rmSync(this.dir, { recursive: true, force: true });
	}

	/** Chooses from the workspace picker. */
	async pick(name: string) {
		await this.page.getByRole('button', { name: /^Workspace / }).click();
		await this.page.getByRole('menuitemradio', { name }).or(this.page.getByRole('menuitem', { name })).click();
	}

	/** Adds the pretend Jentera as a workspace, signed in as someone it knows. */
	async add(name: string, user: string) {
		const { page } = this;
		await this.pick('Tambah workspace');
		await page.getByLabel('Alamat Jentera').fill(jentera);
		await page.getByLabel('Nama workspace').fill(name);
		await page.getByRole('button', { name: 'Login lewat browser' }).click();
		await expect(page.getByRole('heading', { name: 'Selesaikan login di browser' })).toBeVisible();
		const browser = await page.context().browser()!.newContext();
		const login = await browser.newPage();
		// Jentera limits how many steps of a login someone can take in a minute.
		const slow = page.getByText('Too many requests');
		const added = page.getByRole('button', { name: `Workspace ${name}`, exact: true });
		await expect(async () => {
			if (await slow.isVisible()) await page.getByRole('button', { name: 'Buka browser lagi' }).click();
			expect((await login.goto(await this.said('browser')))!.status()).not.toBe(429);
			await login.getByRole('link', { name: user, exact: true }).click();
			await expect(slow.or(added).or(page.getByText('Login berhasil, tetapi'))).toBeVisible();
			await expect(slow).toBeHidden({ timeout: 1 });
		}).toPass({ timeout: 80_000, intervals: [5000] });
		await expect(added).toBeVisible();
		await browser.close();
	}

	/** Asks the Jentera of a workspace, as its screens do. */
	async ask<T>(workspace: string, method: string, path: string, body?: unknown): Promise<T> {
		const frame = this.page.frame({ url: (url) => url.origin === this.#origin(workspace) })!;
		return frame.evaluate(
			async ([method, path, body]) => {
				const answer = await fetch(`/v1/${path}`, { method, headers: { 'Content-Type': 'application/json' }, body });
				if (!answer.ok) throw new Error(`${method} ${path}: ${answer.status} ${await answer.text()}`);
				return answer.status === 204 ? undefined : (await answer.json()).data;
			},
			[method, path, body === undefined ? undefined : JSON.stringify(body)] as const
		);
	}
	#origins = new Map<string, string>();
	#origin(workspace: string) {
		return this.#origins.get(workspace);
	}
	async open(workspace: string) {
		await this.pick(workspace);
		const src = await this.page.getByTitle(`Workspace ${workspace}`).getAttribute('src');
		this.#origins.set(workspace, new URL(src!).origin);
		await expect(this.page.frameLocator(`[title="Workspace ${workspace}"]`).getByRole('heading', { name: 'Dashboard' })).toBeVisible();
	}
}

/** The pretend server of the backend's "make mock", with a real sshd. */
export const machine = (script: string) => execFileSync('docker', ['exec', 'jentera-mock-server', 'bash', '-c', script], { encoding: 'utf8' });

/** Installs the Jentera Agent on the pretend server, as its owner does with the command that Jentera shows. Returns its id. */
export async function connect(app: App, name: string) {
	const ask = <T>(method: string, path: string, body?: unknown) => app.ask<T>('Kantor', method, path, body);
	const made = await ask<{ server: { id: string }; enrollment: { command: string } }>('POST', 'servers', {
		name, host: '127.0.0.1', port: 2222, username: 'jentera', tags: []
	});
	machine(`set -o pipefail; script -qec '${made.enrollment.command}' /dev/null < <(sleep 1; echo y; sleep 1)`);
	const key = await ask<{ fingerprint: string }>('POST', `servers/${made.server.id}/host-key/scan`);
	await ask('POST', `servers/${made.server.id}/connect`, { fingerprint: key.fingerprint });
	return made.server.id;
}

export const test = base.extend<{ app: App }>({
	app: async ({ page }, use) => {
		const app = new App();
		app.page = page;
		const errors: Error[] = [];
		page.on('pageerror', (error) => errors.push(error));
		await page.goto(await app.said('alamat'));
		await use(app);
		expect(errors).toEqual([]);
		app.stop();
	}
});
export { expect };
