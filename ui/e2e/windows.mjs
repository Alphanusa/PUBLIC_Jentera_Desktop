/**
 * Uses the installed app on a real Windows through the debugging port of its WebView2
 * (see build/windows/try.ps1): node windows.mjs <address of the fake> <folder> <pictures> [tray]
 */
import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { chromium, expect } from '@playwright/test';

const [address, work, shots, part] = process.argv.slice(2);
const wait = (ms) => new Promise((done) => setTimeout(done, ms));
const step = (text) => console.log(new Date().toISOString().slice(11, 19), text);

let browser;
for (let i = 0; i < 60 && !browser; i++) browser = await chromium.connectOverCDP('http://127.0.0.1:9333').catch(() => wait(1000));
if (!browser) throw new Error('the window did not open');
const context = browser.contexts()[0];
const page = context.pages()[0] ?? (await context.waitForEvent('page'));
page.setDefaultTimeout(30_000);
page.on('pageerror', (e) => step(`PAGEERROR ${e.stack}`));
step(`WebView2 ${browser.version()}`);

const powershell = (script, ...args) =>
	execFileSync('powershell', ['-NoProfile', '-File', join(import.meta.dirname, `../../build/windows/${script}.ps1`), ...args], { encoding: 'utf8' }).trim();
/** The whole screen, as Windows shows it. */
const screen = (name) => powershell('shot', join(shots, `${name}-layar.png`));
/** The page too, as WebView2 draws it. */
async function shot(name) {
	screen(name);
	await page.screenshot({ path: join(shots, `${name}.png`), timeout: 5000 }).catch((e) => step(`no picture: ${e}`));
}

async function login() {
	await page.getByRole('button', { name: 'Workspace Lokal' }).click();
	await shot('1-pemilih-workspace');
	await page.getByRole('menuitem', { name: 'Tambah workspace' }).click();
	await page.getByLabel('Alamat Jentera').fill(address);
	await page.getByLabel('Nama workspace').fill('Kantor');
	await page.getByRole('button', { name: 'Login lewat browser' }).click();
	await expect(page.getByRole('button', { name: 'Workspace Kantor', exact: true })).toBeVisible({ timeout: 90_000 });
	step('login lewat browser');
}

/** Tray and notifications, as the account that owns the desktop. */
async function tray() {
	await login();
	await page.getByRole('banner').getByRole('button', { name: 'Komputer ini' }).click();
	await page.getByText('Komputer ini belum bisa dikontrol').waitFor();
	await shot('7-administrator');

	await page.getByRole('button', { name: 'Kecilkan' }).click();
	await fetch(`${address}/uji/izin/satu`, { method: 'POST' });
	await wait(4000);
	// Windows Server does not disturb, so they only show up in the list.
	powershell('tray', 'notifications');
	await wait(3000);
	screen('8-notifikasi');
	powershell('tray', 'notifications');
	await wait(1000);

	step(`ikon tray: ${powershell('tray', 'right')}`);
	await wait(1500);
	screen('9-menu-tray');
	powershell('tray', 'left');
	await wait(3000);
	await expect.poll(() => page.evaluate(() => document.visibilityState)).toBe('visible');
	step('klik ikon tray membuka jendela');
	await shot('10-klik-tray');
}

/** The dialog of Windows, first closed without a choice. */
async function pickFolder() {
	const pick = page.getByRole('button', { name: 'Pilih folder' });
	const answer = async (...folder) => {
		await pick.click();
		await wait(3000);
		screen('2-pilih-folder');
		powershell('folder', 'Pilih folder project untuk AI', ...folder);
		await expect(pick).toBeEnabled();
		await expect(page.getByText('Pemilih folder tidak bisa dibuka')).toBeHidden();
	};
	await answer();
	await expect(page.getByText(/\\uji\\projects$/)).toBeVisible();
	await answer(work);
	await expect(page.getByText(work, { exact: true })).toBeVisible();
	step('folder project dipilih');
	await shot('2-folder-project');
}

async function use() {
	await shot('1-mulai');
	await login();
	await shot('2-login');

	// The page itself comes from 127.0.0.1, which AI apps elsewhere can not reach.
	const web = page.frameLocator('[title="Workspace Kantor"]');
	await web.getByRole('link', { name: 'Koneksi', exact: true }).click();
	await expect(web.getByText(`${address}/mcp`, { exact: true })).toBeVisible();
	step('Koneksi memakai alamat Jentera');

	await page.getByRole('banner').getByRole('button', { name: 'Komputer ini' }).click();
	// Neither was ever on this computer.
	for (const program of ['Codex', 'Claude Code']) await page.getByText(`${program} belum terpasang di komputer ini`).waitFor();
	step('login Codex dan Claude Code dicek');
	await page.getByRole('switch', { name: 'Izinkan Kantor' }).click();
	await expect(page.getByLabel('Nama komputer')).toBeEnabled();
	step(`nama komputer: ${await page.getByLabel('Nama komputer').inputValue()}`);
	await pickFolder();
	await page.getByRole('button', { name: 'Izinkan', exact: true }).click();
	await page.getByText('tampil sebagai').waitFor();
	await page.getByRole('button', { name: 'Buka Build aplikasi Windows' }).waitFor();
	step('komputer tersambung, terminal terbuka');
	await shot('3-komputer-ini');

	await page.getByRole('button', { name: 'Buka Build aplikasi Windows' }).click();
	await wait(8000);
	const size = await page.locator('.xterm-screen').boundingBox();
	step(`terminal ${JSON.stringify(size)}`);
	await shot('4-terminal');
	expect(size.width).toBeGreaterThan(300);

	await page.getByRole('button', { name: 'Ambil alih' }).click();
	await page.getByText('Kamu memegang kendali').waitFor();
	const file = join(work, 'hasil.txt');
	await page.keyboard.type(`Set-Content '${file}' 'diketik di aplikasi'\r`);
	await expect.poll(() => existsSync(file) && readFileSync(file, 'utf8').trim(), { timeout: 20_000 }).toBe('diketik di aplikasi');
	step('perintah yang diketik berjalan');
	await shot('5-ambil-alih');

	await page.getByRole('button', { name: 'Tutup jendela' }).click();
	await wait(2000);
	step('jendela ditutup');
	screen('6-ditutup');
}

try {
	await page.getByRole('button', { name: 'Workspace Lokal' }).waitFor();
	await (part === 'tray' ? tray() : use());
} catch (e) {
	step(`GAGAL ${e}`);
	step(`di layar: ${await page.locator('body').innerText().catch(String)}`);
	await shot('gagal');
	process.exit(1);
}
process.exit(0);
