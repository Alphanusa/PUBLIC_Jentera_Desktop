import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { App, expect, test as base } from './app.ts';
import { install } from './programs.ts';

type Account = { label: string; kind: string; note: string; ask_first: boolean; managed: boolean; enabled: boolean; status: string };

const test = base.extend<{ home: string }>({
	home: async ({}, use) => {
		const home = mkdtempSync(join(tmpdir(), 'jentera-rumah-'));
		install(home, 'pribadi@contoh.id');
		await use(home);
		rmSync(home, { recursive: true, force: true });
	},
	app: async ({ page, home }, use) => {
		const app = new App({ HOME: home });
		app.page = page;
		await page.goto(await app.said('alamat'));
		await use(app);
		app.stop();
	}
});
const shot = (app: App, name: string) => process.env.SHOTS && app.page.screenshot({ path: `${process.env.SHOTS}/${name}.png`, fullPage: true });

test('profiles belong to the computer, and a workspace uses only those it may', async ({ app, home }) => {
	const { page } = app;
	await app.add('Kantor', 'admin');
	await app.open('Kantor');
	await page.getByRole('banner').getByRole('button', { name: 'Komputer ini' }).click();
	const profiles = page.getByRole('region', { name: 'Profil AI' });
	const row = (name: string) => profiles.getByRole('listitem').filter({ hasText: name });
	await expect(row('Claude Code bawaan')).toContainText('Login sebagai pribadi@contoh.id, paket max');
	await expect(row('Codex bawaan')).toContainText('Belum login. Jalankan codex di terminal komputer ini');

	const name = `profil-${Date.now()}`;
	await page.getByRole('switch', { name: 'Izinkan Kantor' }).click();
	await page.getByLabel('Nama komputer').fill(name);
	await page.getByRole('button', { name: 'Izinkan', exact: true }).click();
	await expect(page.getByText(`tampil sebagai ${name}`)).toBeVisible();
	const server = (await app.ask<{ id: string; name: string }[]>('Kantor', 'GET', 'servers')).find((s) => s.name === name)!;
	const accounts = async () =>
		(await app.ask<{ accounts: Account[] }>('Kantor', 'GET', `servers/${server.id}/ai`)).accounts.filter((a) => a.enabled);
	await expect(page.getByText('Kantor belum bisa memakai AI di komputer ini')).toBeVisible();
	await expect(page.getByText('perlu diperbarui')).toBeHidden();
	expect(await accounts()).toEqual([]);
	await shot(app, 'profil-1-awal');

	await page.getByRole('button', { name: 'Tambah profil' }).click();
	await page.getByLabel('Nama profil').fill('Claude kantor');
	await page.getByLabel('Catatan pemakaian').fill('Jangan sering dipakai');
	await page.getByRole('switch', { name: 'Tanya dulu sebelum dipakai' }).check();
	await page.getByRole('switch', { name: 'Kantor', exact: true }).check();
	await shot(app, 'profil-2-tambah');
	await page.getByRole('button', { name: 'Tambah dan login' }).click();
	const login = page.getByRole('dialog', { name: 'Login Claude Code, Claude kantor' });
	await login.getByLabel('Kode dari halaman login').fill('salah');
	await shot(app, 'profil-3-login');
	await login.getByRole('button', { name: 'Kirim kode' }).click();
	await expect(login).toContainText("Login belum berhasil Claude Code: That code wasn't accepted.");
	await login.getByRole('button', { name: 'Coba lagi' }).click();
	await login.getByRole('button', { name: 'Browser tidak terbuka? Buka di sini' }).click();
	expect(await app.said('browser')).toContain('https://claude.ai/oauth/authorize');
	await login.getByLabel('Kode dari halaman login').fill('kantor@contoh.id');
	await login.getByRole('button', { name: 'Kirim kode' }).click();
	await expect(login).toBeHidden();
	await expect(row('Claude kantor')).toContainText('Login sebagai kantor@contoh.id');
	await expect(row('Claude kantor')).toContainText('AI tanya dulu sebelum memakainya');
	await expect(page.getByText('Kantor belum bisa memakai AI')).toBeHidden();
	expect(readFileSync(join(home, '.claude/masuk'), 'utf8')).toBe('pribadi@contoh.id');
	await expect.poll(accounts, { timeout: 20_000 }).toMatchObject([
		{ label: 'Claude kantor', note: 'Jangan sering dipakai', ask_first: true, managed: true, status: 'logged_in' }
	]);

	// The login that was here already works only once the user says so, and in their order.
	await page.getByRole('button', { name: 'Atur Claude Code bawaan' }).click();
	await expect(page.getByLabel('Nama profil')).toBeHidden();
	await page.getByRole('switch', { name: 'Kantor', exact: true }).check();
	await page.getByRole('button', { name: 'Simpan' }).click();
	await expect(row('Claude Code bawaan')).toContainText('Boleh dipakai Kantor');
	const kinds = async () => (await accounts()).map((a) => a.kind);
	await expect.poll(kinds, { timeout: 20_000 }).toEqual(['builtin', 'subscription']);
	await profiles.getByRole('button', { name: 'Naikkan Claude Code, Claude kantor' }).click();
	await expect.poll(kinds, { timeout: 20_000 }).toEqual(['subscription', 'builtin']);

	// Codex waits for the browser itself.
	await page.getByRole('button', { name: 'Tambah profil' }).click();
	await page.getByRole('radio', { name: 'Codex' }).check();
	await page.getByLabel('Nama profil').fill('Pribadi');
	await page.getByRole('button', { name: 'Tambah dan login' }).click();
	await expect(page.getByRole('dialog')).toContainText('Selesaikan login di browser');
	await page.getByRole('button', { name: 'Batal' }).click();
	await expect(row('Codex, Pribadi')).toContainText('Belum login');
	await page.getByRole('button', { name: 'Login Codex, Pribadi' }).click();
	await expect(page.getByRole('dialog')).toContainText('Selesaikan login di browser');
	await expect.poll(() => app.said('browser')).toContain('https://auth.openai.com/');
	writeFileSync(join(home, 'browser-selesai'), '');
	await expect(row('Codex, Pribadi')).toContainText('Login sebagai codex@contoh.id, paket plus');
	await shot(app, 'profil-4-lengkap');

	const folders = () => readdirSync(join(home, '.jentera/ai'));
	expect(folders()).toHaveLength(2);
	await row('Claude kantor').getByRole('button', { name: /^Tindakan/ }).click();
	await page.getByRole('button', { name: 'Hapus', exact: true }).click();
	await page.getByRole('button', { name: 'Hapus profil' }).click();
	await expect(row('Claude kantor')).toHaveCount(0);
	expect(folders()).toHaveLength(1);
	await expect.poll(kinds, { timeout: 20_000 }).toEqual(['builtin']);
	expect(existsSync(join(home, '.claude/masuk'))).toBe(true);
});
