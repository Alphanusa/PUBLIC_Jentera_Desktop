import { spawn, type ChildProcess } from 'node:child_process';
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

	constructor() {
		this.#process = spawn(program, { env: { ...process.env, JENTERA_DATA: this.dir, JENTERA_TEST_KOMPUTER: '1' }, stdio: ['pipe', 'pipe', 'inherit'] });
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

	/** Adds the pretend Jentera as a workspace, signed in as someone it knows. */
	async add(name: string, user: string) {
		const { page } = this;
		await page.getByRole('button', { name: 'Tambah workspace' }).first().click();
		await page.getByLabel('Alamat Jentera').fill(jentera);
		await page.getByLabel('Nama workspace').fill(name);
		await page.getByRole('button', { name: 'Login lewat browser' }).click();
		await expect(page.getByRole('heading', { name: 'Selesaikan login di browser' })).toBeVisible();
		const browser = await page.context().browser()!.newContext();
		const login = await browser.newPage();
		const address = await this.said('browser');
		// Jentera limits how often someone can start to log in.
		await expect(async () => expect((await login.goto(address))!.status()).not.toBe(429)).toPass({ timeout: 40_000 });
		await login.getByRole('link', { name: user, exact: true }).click();
		await expect(page.getByRole('tab', { name })).toHaveAttribute('aria-selected', 'true');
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
		await this.page.getByRole('tab', { name: workspace }).click();
		const src = await this.page.getByTitle(`Workspace ${workspace}`).getAttribute('src');
		this.#origins.set(workspace, new URL(src!).origin);
		await expect(this.page.frameLocator(`[title="Workspace ${workspace}"]`).getByRole('heading', { name: 'Dashboard' })).toBeVisible();
	}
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
