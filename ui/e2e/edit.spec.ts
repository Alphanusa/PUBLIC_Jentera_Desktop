import { execFileSync } from 'node:child_process';
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { basename, join } from 'node:path';
import { App, expect, test as base } from './app.ts';

/** The pretend server of the backend's "make mock", with a real sshd. */
const machine = (script: string) => execFileSync('docker', ['exec', 'jentera-mock-server', 'bash', '-c', script], { encoding: 'utf8' });

const test = base.extend<{ tools: string }>({
	/** A folder in PATH with an editor that only writes down what it opens. */
	tools: async ({}, use) => {
		const tools = mkdtempSync(join(tmpdir(), 'jentera-editor-'));
		writeFileSync(join(tools, 'code'), `#!/bin/sh\nprintf '%s\\n' "$1" >>${tools}/dibuka\n`, { mode: 0o755 });
		await use(tools);
		rmSync(tools, { recursive: true });
	},
	app: async ({ page, tools }, use) => {
		const app = new App({ PATH: `${tools}:${process.env.PATH}` });
		app.page = page;
		await page.goto(await app.said('alamat'));
		await use(app);
		app.stop();
	}
});

/** Installs the Jentera Agent on the pretend server, as its owner does with the command that Jentera shows. */
async function connect(app: App, name: string) {
	const ask = <T>(method: string, path: string, body?: unknown) => app.ask<T>('Kantor', method, path, body);
	const made = await ask<{ server: { id: string }; enrollment: { command: string } }>('POST', 'servers', {
		name, host: '127.0.0.1', port: 2222, username: 'jentera', tags: []
	});
	machine(`set -o pipefail; script -qec '${made.enrollment.command}' /dev/null < <(sleep 1; echo y; sleep 1)`);
	const key = await ask<{ fingerprint: string }>('POST', `servers/${made.server.id}/host-key/scan`);
	await ask('POST', `servers/${made.server.id}/connect`, { fingerprint: key.fingerprint });
}

test('files of a server open in an editor here, and every save goes back', async ({ app, tools }) => {
	const { page } = app;
	const shot = (name: string) => process.env.SHOTS && page.screenshot({ path: `${process.env.SHOTS}/${name}.png` });
	const opened = () => (existsSync(`${tools}/dibuka`) ? readFileSync(`${tools}/dibuka`, 'utf8').trim().split('\n') : []);
	await app.add('Kantor', 'admin');
	await app.open('Kantor');
	const name = `uji-${Date.now()}`;
	await connect(app, name);
	machine(`
		cd /home/jentera && printf 'port=80\\r\\n' >app.conf && chmod 640 app.conf && chown jentera: app.conf
		echo root >milik-root.conf && chmod 644 milik-root.conf && install -d -o root -m 755 etc && mv milik-root.conf etc/`);

	const web = page.frameLocator('[title="Workspace Kantor"]');
	await web.getByRole('link', { name: 'File', exact: true }).click();
	await web.getByLabel('Server', { exact: true }).selectOption({ label: name });
	const open = async (file: string) => {
		await web.getByRole('button', { name: `Tindakan untuk ${file}` }).click();
		await web.getByRole('button', { name: 'Buka di VS Code' }).click();
		await expect.poll(() => opened().map((path) => basename(path))).toContain(file);
		return opened().at(-1)!;
	};
	const list = web.getByRole('region', { name: 'Dibuka di VS Code' });
	const onServer = (file: string) => machine(`cd /home/jentera && stat -c '%a %U' ${file} && cat ${file}`);

	const copy = await open('app.conf');
	expect(readFileSync(copy, 'utf8')).toBe('port=80\r\n');
	writeFileSync(copy, 'port=8080\r\n');
	await expect(list).toContainText('Tersimpan ke server');
	expect(onServer('app.conf')).toBe('640 jentera\nport=8080\r\n');
	await shot('edit-1-tersimpan');

	machine(`printf 'port=443\\r\\n' >/home/jentera/app.conf`);
	writeFileSync(copy, 'port=9000\r\n');
	await expect(list).toContainText('Berubah di server, belum tersimpan');
	expect(await app.said('notifikasi')).toBe('app.conf belum tersimpan ke server');
	expect(onServer('app.conf')).toContain('port=443');
	await list.getByRole('button', { name: 'Pilih versi' }).click();
	await shot('edit-2-konflik');
	await web.getByRole('button', { name: 'Timpa' }).click();
	await expect(list).toContainText('Tersimpan ke server');
	expect(onServer('app.conf')).toBe('640 jentera\nport=9000\r\n');

	await web.getByRole('link', { name: 'etc' }).click();
	writeFileSync(await open('milik-root.conf'), 'diubah\n');
	await expect(list).toContainText('File milik root hanya bisa diubah lewat terminal, dengan izin sudo');
	expect(onServer('etc/milik-root.conf')).toBe('644 root\nroot\n');
	await shot('edit-3-milik-root');

	app.tray('keluar');
	await expect(page.getByRole('dialog')).toContainText('2 file dari server masih terbuka di editor');
	await shot('edit-4-keluar');
	await page.getByRole('button', { name: 'Batal' }).click();
	await list.getByRole('button', { name: 'Selesai mengedit milik-root.conf' }).click();
	await web.getByRole('button', { name: 'Buang' }).click();
	await list.getByRole('button', { name: 'Selesai mengedit app.conf' }).click();
	await expect(list).toHaveCount(0);
	expect(readdirSync(join(app.dir, 'edit'), { recursive: true, withFileTypes: true }).filter((e) => e.isFile())).toEqual([]);

	await page.getByRole('banner').getByRole('button', { name: 'Komputer ini' }).click();
	await page.getByRole('button', { name: 'Pengaturan aplikasi' }).click();
	const choice = page.getByLabel('Editor untuk file di server');
	await expect(choice.getByRole('option').first()).toHaveText('Otomatis, sekarang VS Code');
	await page.getByRole('button', { name: 'Pilih program lain' }).click();
	app.tray(`folder ${tools}/dibuka`);
	await expect(page.getByText('Itu bukan program yang bisa dijalankan')).toBeVisible();
	writeFileSync(`${tools}/editorku`, readFileSync(`${tools}/code`), { mode: 0o755 });
	await page.getByRole('button', { name: 'Pilih program lain' }).click();
	app.tray(`folder ${tools}/editorku`);
	await expect(choice).toHaveValue(`${tools}/editorku`);
	await shot('edit-5-pengaturan');
	await app.pick('Kantor');
	await web.getByRole('button', { name: 'Tindakan untuk milik-root.conf' }).click();
	await expect(web.getByRole('button', { name: 'Buka di editorku' })).toBeVisible();
	await shot('edit-6-menu');
});

test('a file of a skill opens in the same editor', async ({ app, tools }) => {
	const { page } = app;
	const web = page.frameLocator('[title="Workspace Lokal"]');
	await web.getByRole('link', { name: 'Skill', exact: true }).click();
	await web.getByRole('link', { name: 'Tambah skill' }).first().click();
	await web.getByLabel('Nama', { exact: true }).fill('ponytail');
	await web.getByLabel('Kegunaan').fill('Kode sesederhana mungkin');
	await web.getByLabel('Isi SKILL.md').fill('Pakai yang sudah ada.');
	await web.getByRole('button', { name: 'Simpan', exact: true }).click();
	await expect(web.getByRole('heading', { name: 'ponytail' })).toBeVisible();

	await web.getByRole('button', { name: 'Buka di VS Code' }).click();
	await expect.poll(() => existsSync(`${tools}/dibuka`)).toBe(true);
	const copy = readFileSync(`${tools}/dibuka`, 'utf8').trim();
	expect(basename(copy)).toBe('SKILL.md');
	expect(readFileSync(copy, 'utf8')).toBe('Pakai yang sudah ada.');
	writeFileSync(copy, 'Pakai yang sudah ada.\nTanpa pustaka baru.\n');
	const list = web.getByRole('region', { name: 'Dibuka di VS Code' });
	await expect(list).toContainText('Tersimpan ke server');
	// The page shows what the other editor saved.
	await expect(web.getByLabel('Isi SKILL.md')).toHaveValue(/Tanpa pustaka baru\./);
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/edit-7-skill.png` });
	await list.getByRole('button', { name: 'Selesai mengedit SKILL.md' }).click();
	await expect(list).toHaveCount(0);
	expect(existsSync(copy)).toBe(false);
});
