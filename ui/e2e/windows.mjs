/**
 * Uses the installed app on a real Windows through the debugging port of its WebView2
 * (see build/windows/try.ps1): node windows.mjs <address of the fake> <folder> <pictures>
 */
import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { chromium, expect } from '@playwright/test';

const [address, work, shots] = process.argv.slice(2);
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

/** The page as WebView2 draws it, and the whole screen as Windows shows it. */
async function shot(name) {
	await page.screenshot({ path: join(shots, `${name}.png`) }).catch((e) => step(`no picture: ${e}`));
	execFileSync('powershell', ['-NoProfile', '-File', join(import.meta.dirname, '../../build/windows/shot.ps1'), join(shots, `${name}-layar.png`)]);
}

try {
	await page.getByRole('tab', { name: 'Lokal' }).waitFor();
	await shot('1-mulai');

	await page.getByRole('button', { name: 'Tambah workspace' }).first().click();
	await page.getByLabel('Alamat Jentera').fill(address);
	await page.getByLabel('Nama workspace').fill('Kantor');
	await page.getByRole('button', { name: 'Login lewat browser' }).click();
	await expect(page.getByRole('tab', { name: 'Kantor' })).toHaveAttribute('aria-selected', 'true', { timeout: 90_000 });
	step('login lewat browser');
	await shot('2-login');

	await page.getByRole('tab', { name: 'Komputer ini' }).click();
	await page.getByRole('switch', { name: 'Izinkan Kantor' }).click();
	await expect(page.getByLabel('Nama komputer')).toBeEnabled();
	step(`nama komputer: ${await page.getByLabel('Nama komputer').inputValue()}`);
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
	step('jendela ditutup, aplikasi tetap di tray');
	await shot('6-tray');
} catch (e) {
	step(`GAGAL ${e}`);
	await shot('gagal');
	process.exit(1);
}
process.exit(0);
