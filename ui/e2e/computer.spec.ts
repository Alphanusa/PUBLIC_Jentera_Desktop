import { existsSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { homedir, hostname, tmpdir } from 'node:os';
import { join } from 'node:path';
import { App, expect, jentera, test } from './app.ts';

type Server = { id: string; name: string; description: string; status: string; project_folder: string };
type Session = { id: string; name: string; status: string };

const shot = (app: App, name: string) => process.env.SHOTS && app.page.screenshot({ path: `${process.env.SHOTS}/${name}.png` });

test('a workspace controls this computer only while the user allows it', async ({ app }) => {
	const { page } = app;
	const computer = page.getByRole('banner').getByRole('button', { name: 'Komputer ini' });
	const name = `uji-${Date.now()}`;

	await computer.click();
	await expect(page.getByRole('heading', { name: 'Belum ada workspace Jentera' })).toBeVisible();
	await shot(app, '1-kosong');

	await app.add('Kantor', 'admin');
	await app.open('Kantor');
	await computer.click();
	const allow = page.getByRole('switch', { name: 'Izinkan Kantor' });
	await expect(allow).not.toBeChecked();
	await expect(page.getByText('Tidak bisa membuka terminal atau file di komputer ini')).toBeVisible();
	await shot(app, '2-mati');

	await allow.click();
	await expect(page.getByLabel('Nama komputer')).toHaveValue(hostname());
	await page.getByLabel('Nama komputer').fill(name);
	await page.getByRole('textbox', { name: 'Deskripsi' }).fill('Laptop uji');
	const pick = page.getByRole('button', { name: 'Pilih folder' });
	const folder = (path: string) => page.getByText(path, { exact: true });
	await expect(folder(`${homedir()}/projects`)).toBeVisible();
	await pick.click();
	app.tray('folder'); // closed without a choice
	await expect(pick).toBeEnabled();
	await expect(folder(`${homedir()}/projects`)).toBeVisible();
	await pick.click();
	app.tray(`folder ${homedir()}`);
	await expect(page.getByText('Pilih folder khusus di drive komputer ini')).toBeVisible();
	await pick.click();
	app.tray(`folder ${app.dir}/kerja`);
	await expect(folder(`${app.dir}/kerja`)).toBeVisible();
	await shot(app, '3-izinkan');
	await page.getByRole('button', { name: 'Izinkan', exact: true }).click();
	await expect(page.getByText(`Komputer ini tampil sebagai ${name}, belum ada sesi`)).toBeVisible();
	await expect(allow).toBeChecked();

	const mine = async () => (await app.ask<Server[]>('Kantor', 'GET', 'servers')).find((s) => s.name.startsWith(name));
	await expect.poll(mine).toMatchObject({ name, description: 'Laptop uji', status: 'connected', project_folder: `${app.dir}/kerja` });
	const server = (await mine())!;

	// Another folder reaches the workspace while the computer stays connected.
	await page.getByRole('button', { name: 'Pengaturan aplikasi' }).click();
	await expect(folder(`${app.dir}/kerja`)).toBeVisible();
	await pick.click();
	app.tray(`folder ${app.dir}/lain`);
	await expect(folder(`${app.dir}/lain`)).toBeVisible();
	await expect.poll(mine).toMatchObject({ project_folder: `${app.dir}/lain` });
	await shot(app, '9-pengaturan');
	await computer.click();

	const open = (title: string) =>
		app.ask<Session>('Kantor', 'POST', 'sessions', { server_id: server.id, name: title, purpose: 'Mencoba installer baru', working_directory: app.dir });
	await open('Build aplikasi Windows');
	await expect(page.getByText(`Mencoba installer baru di ${app.dir}`)).toBeVisible();
	await expect(page.getByText(`tampil sebagai ${name}, 1 sesi berjalan`)).toBeVisible();
	await shot(app, '4-aktif');

	await page.getByRole('button', { name: 'Buka Build aplikasi Windows' }).click();
	await expect(page.getByText('Kamu sedang mengamati')).toBeVisible();
	await shot(app, '5-mengamati');
	const file = join(app.dir, 'diketik');
	await page.keyboard.type(`touch ${file}-diam\n`);
	await page.getByRole('button', { name: 'Ambil alih' }).click();
	await expect(page.getByText('Kamu memegang kendali')).toBeVisible();
	await page.keyboard.type(`touch ${file}\n`);
	await expect.poll(() => existsSync(file)).toBe(true);
	expect(existsSync(`${file}-diam`)).toBe(false);
	await shot(app, '6-kendali');
	await page.keyboard.type(`touch ${file}-mulai; sleep 1000\n`);
	await expect.poll(() => existsSync(`${file}-mulai`)).toBe(true);
	await page.getByRole('button', { name: 'Interrupt' }).click();
	await expect(page.locator('.xterm-helper-textarea')).toBeFocused();
	await page.keyboard.type(`touch ${file}-lagi\n`);
	await expect.poll(() => existsSync(`${file}-lagi`)).toBe(true);
	await page.getByRole('button', { name: 'Kembalikan ke Kantor' }).click();
	await expect(page.getByText('Kamu sedang mengamati')).toBeVisible();
	await page.getByRole('region', { name: 'Build aplikasi Windows' }).getByRole('button', { name: 'Komputer ini' }).click();

	await page.getByRole('button', { name: 'Ubah nama dan deskripsi' }).click();
	await expect(page.getByRole('textbox', { name: 'Deskripsi' })).toHaveValue('Laptop uji');
	await page.getByLabel('Nama komputer').fill(`${name}-baru`);
	await page.getByRole('button', { name: 'Simpan' }).click();
	await expect(page.getByText(`tampil sebagai ${name}-baru`)).toBeVisible();
	expect(await mine()).toMatchObject({ name: `${name}-baru`, description: 'Laptop uji' });

	await page.getByRole('button', { name: 'Hentikan Build aplikasi Windows' }).click();
	await page.getByRole('button', { name: 'Hentikan', exact: true }).click();
	await expect(page.getByText('belum ada sesi')).toBeVisible();

	await open('Satu');
	await open('Dua');
	await expect(page.getByText('2 sesi berjalan')).toBeVisible();
	await page.getByRole('button', { name: 'Hentikan semua' }).click();
	await expect(page.getByText('2 sesi AI di komputer ini langsung berhenti.')).toBeVisible();
	await shot(app, '7-hentikan-semua');
	await page.getByRole('dialog').getByRole('button', { name: 'Hentikan semua' }).click();
	await expect(page.getByText('belum ada sesi')).toBeVisible();

	await open('Tiga');
	await expect(page.getByText('1 sesi berjalan')).toBeVisible();
	await allow.click();
	await expect(page.getByText('1 sesi AI di komputer ini langsung berhenti.')).toBeVisible();
	await page.getByRole('button', { name: 'Berhenti izinkan' }).click();
	await expect(allow).not.toBeChecked();
	await expect(page.getByText('Sesi AI di komputer ini', { exact: true })).toBeHidden();
	await expect.poll(async () => (await mine())!.status).not.toBe('connected');
	await expect(open('Empat')).rejects.toThrow();

	// Allowing it again uses the entry that it already has.
	await allow.click();
	await expect(page.getByLabel('Nama komputer')).toHaveValue(`${name}-baru`);
	await page.getByRole('button', { name: 'Izinkan', exact: true }).click();
	await expect(page.getByText(`tampil sebagai ${name}-baru`)).toBeVisible();
	expect((await mine())!.id).toBe(server.id);

	// Revoked in the workspace, once it knows that the terminals ended.
	await expect(() => app.ask('Kantor', 'DELETE', `servers/${server.id}`)).toPass({ timeout: 20_000 });
	await expect(page.getByText('Akses dicabut dari Kantor')).toBeVisible();
	await expect(allow).not.toBeChecked();
	await shot(app, '8-dicabut');
});

test('the tray asks before it stops something, and quitting waits for an answer', async ({ app }) => {
	const { page } = app;
	await app.add('Kantor', 'admin');
	await app.open('Kantor');
	const id = await page.evaluate(async () => {
		const text = await new Promise<string>((done) => {
			const events = new EventSource('/api/events');
			events.addEventListener('state', (e) => { events.close(); done(e.data); });
		});
		return JSON.parse(text).workspaces[1].id as string;
	});
	app.tray(`tanya allow ${id}`);
	await expect(page.getByRole('heading', { name: 'Izinkan Kantor mengontrol komputer ini?' })).toBeVisible();
	const name = `tray-${Date.now()}`;
	await page.getByLabel('Nama komputer').fill(name);
	await page.getByRole('button', { name: 'Izinkan', exact: true }).click();
	await expect(page.getByText(`tampil sebagai ${name}`)).toBeVisible();
	const mine = async () => (await app.ask<Server[]>('Kantor', 'GET', 'servers')).find((s) => s.name === name);
	await expect.poll(mine).toMatchObject({ status: 'connected' });
	const server = (await mine())!;
	await app.ask('Kantor', 'POST', 'sessions', { server_id: server.id, name: 'Satu', working_directory: app.dir });
	await expect(page.getByText('1 sesi berjalan')).toBeVisible();

	app.tray('keluar');
	await expect(page.getByRole('heading', { name: 'Keluar dari Jentera?' })).toBeVisible();
	await page.getByRole('button', { name: 'Batal' }).click();
	expect(app.running).toBe(true);

	app.tray('keluar');
	await page.getByRole('button', { name: 'Keluar', exact: true }).click();
	await expect.poll(() => app.running).toBe(false);
});

test('a computer that was installed again takes over its old entry', async ({ app, context }) => {
	const name = `lama-${Date.now()}`;
	const allow = async (one: App) => {
		await one.add('Kantor', 'admin');
		await one.open('Kantor');
		await one.page.getByRole('banner').getByRole('button', { name: 'Komputer ini' }).click();
		await one.page.getByRole('switch', { name: 'Izinkan Kantor' }).click();
		await one.page.getByLabel('Nama komputer').fill(name);
		await one.page.getByRole('button', { name: 'Izinkan', exact: true }).click();
	};
	const id = async (one: App) => (await one.ask<Server[]>('Kantor', 'GET', 'servers')).find((s) => s.name === name)!.id;
	await allow(app);
	await expect(app.page.getByText(`tampil sebagai ${name}`)).toBeVisible();
	const before = await id(app);

	const again = new App();
	again.page = await context.newPage();
	try {
		await again.page.goto(await again.said('alamat'));
		await allow(again);
		// Not while the other one is still connected.
		await expect(again.page.getByText('Nama itu sudah dipakai di Kantor.')).toBeVisible();
		await expect(again.page.getByRole('button', { name: 'Ini komputer yang sama' })).toBeHidden();
		app.stop();
		await expect(async () => {
			await again.page.getByRole('button', { name: 'Izinkan', exact: true }).click();
			await expect(again.page.getByRole('button', { name: 'Ini komputer yang sama' })).toBeVisible({ timeout: 1000 });
		}).toPass({ timeout: 20_000 });
		await again.page.getByRole('button', { name: 'Ini komputer yang sama' }).click();
		await expect(again.page.getByText(`tampil sebagai ${name}`)).toBeVisible();
		expect(await id(again)).toBe(before);
	} finally {
		again.stop();
	}
});

test('settings of the app', async ({ app }) => {
	const { page } = app;
	await app.add('Kantor', 'admin');
	await page.getByRole('banner').getByRole('button', { name: 'Komputer ini' }).click();
	await page.getByRole('button', { name: 'Pengaturan aplikasi' }).click();
	await expect(page.getByText(/^localhost:8080, login sebagai admin/)).toBeVisible();
	for (const [label, on] of [['Jalan saat komputer menyala', false], ['Tetap jalan di tray saat jendela ditutup', true], ['Beri tahu saat AI minta izin atau bertanya', true], ['Beri tahu saat AI selesai bekerja atau gagal', true]] as const) {
		const choice = page.getByRole('switch', { name: label });
		await expect(choice).toBeChecked({ checked: on });
		await choice.click();
		await expect(choice).toBeChecked({ checked: !on });
	}
	await shot(app, '9-pengaturan');

	await page.getByRole('button', { name: 'Ubah nama Kantor' }).click();
	await page.getByRole('textbox', { name: 'Nama workspace' }).fill('Gudang');
	await page.getByRole('button', { name: 'Simpan' }).click();
	const gudang = page.getByRole('button', { name: 'Workspace Gudang', exact: true });
	await expect(gudang).toBeVisible();
	await page.getByRole('button', { name: 'Hapus Gudang' }).click();
	await page.getByRole('button', { name: 'Hapus workspace' }).click();
	await expect(gudang).toBeHidden();
	await expect(page.getByRole('button', { name: 'Workspace Lokal' })).toBeVisible();
});

test('an address that can not become a workspace says why', async ({ app }) => {
	const { page } = app;
	await app.pick('Tambah workspace');
	await page.getByRole('textbox', { name: 'Nama workspace' }).fill('Kantor');
	for (const [address, reason] of [
		['http://localhost:1', 'Alamat tidak bisa dihubungi'],
		// The pretend login provider answers there.
		[new URL(await loginProvider()).origin, 'Alamat ini bukan Jentera'],
		['http://contoh.id', 'https']
	]) {
		await page.getByLabel('Alamat Jentera').fill(address);
		await page.getByRole('button', { name: 'Login lewat browser' }).click();
		await expect(page.getByRole('alert')).toContainText(reason);
		await shot(app, `10-${reason.split(' ')[1] ?? reason}`);
	}
	await page.getByRole('button', { name: 'Batal' }).click();

	// Signed in, but without any permission.
	await app.add('Kantor', 'tamu').catch(() => undefined);
	await expect(page.getByText('Login berhasil, tetapi akunmu belum boleh masuk ke Jentera ini.')).toBeVisible();
	await expect(page.getByRole('button', { name: 'Pakai akun lain' })).toBeVisible();
	await page.getByRole('button', { name: 'Batal' }).click();
	await expect(page.getByRole('button', { name: 'Workspace Kantor' })).toBeHidden();
});

async function loginProvider() {
	const answer = await fetch(`${jentera}/v1/auth/login`, { redirect: 'manual' });
	return answer.headers.get('location')!;
}

test('ways around the popup for administrator rights are named first', async ({ app, context }) => {
	// On Linux this is all that the check for sudo without a password looks at.
	const tools = mkdtempSync(join(tmpdir(), 'jentera-sudo-'));
	writeFileSync(join(tools, 'sudo'), '#!/bin/sh\nexit 0\n', { mode: 0o755 });
	const risky = new App({ PATH: `${tools}:${process.env.PATH}` });
	risky.page = await context.newPage();
	try {
		for (const [one, warned] of [[app, false], [risky, true]] as const) {
			if (one === risky) await one.page.goto(await one.said('alamat'));
			await one.add('Kantor', 'admin');
			await one.page.getByRole('banner').getByRole('button', { name: 'Komputer ini' }).click();
			await one.page.getByRole('switch', { name: 'Izinkan Kantor' }).click();
			await expect(one.page.getByLabel('Nama komputer')).toBeEnabled();
			await expect(one.page.getByText('Akunmu bisa sudo tanpa password')).toBeVisible({ visible: warned });
			await shot(one, warned ? '10-sudo-tanpa-password' : '11-tanpa-risiko');
		}
	} finally {
		risky.stop();
		rmSync(tools, { recursive: true });
	}
});

test('the workspace picker', async ({ app }) => {
	const { page } = app;
	const list = page.getByRole('menu', { name: 'Workspace' });
	await app.add('Kantor', 'admin');
	await app.open('Kantor');
	const kantor = page.getByRole('button', { name: 'Workspace Kantor', exact: true });
	const screens = page.frameLocator('[title="Workspace Kantor"]');

	// It lies over the foot of the web app's menu, whose last entry stays in reach.
	await page.setViewportSize({ width: 1000, height: 420 });
	const last = screens.getByRole('link', { name: 'Pengaturan', exact: true });
	await last.scrollIntoViewIfNeeded();
	const [entry, foot] = [(await last.boundingBox())!, (await kantor.boundingBox())!];
	expect(entry.y + entry.height).toBeLessThanOrEqual(foot.y);
	await page.setViewportSize({ width: 1440, height: 900 });

	await kantor.click();
	await expect(page.getByRole('menuitemradio', { name: 'Kantor' })).toBeChecked();
	await shot(app, 'pemilih-1-terbuka');
	// The list takes the keyboard a moment after it shows.
	await expect(page.getByRole('menuitemradio', { name: 'Kantor' })).toBeFocused();
	await page.keyboard.press('ArrowUp');
	await page.keyboard.press('Enter');
	await expect(page.getByRole('button', { name: 'Workspace Lokal' })).toBeVisible();
	await app.open('Kantor');

	// A click on a page closes the list, also when that page is another document.
	await kantor.click();
	await expect(list).toBeVisible();
	await screens.getByRole('heading', { name: 'Dashboard' }).click();
	await expect(list).toBeHidden();

	// Dialogs of the web app go over it.
	await screens.getByRole('button', { name: 'Hentikan semua AI' }).click();
	await expect(screens.getByRole('dialog')).toBeVisible();
	await expect(kantor).toHaveAttribute('inert');
	await shot(app, 'pemilih-2-dialog');
	await screens.getByRole('button', { name: 'Batal' }).click();
	await expect(kantor).not.toHaveAttribute('inert');

	// The web app's menu is at the bottom of a narrow window, and the picker goes to the top.
	await page.setViewportSize({ width: 768, height: 700 });
	await kantor.click();
	await expect(page.getByRole('menuitem', { name: 'Tambah workspace' })).toBeInViewport({ ratio: 1 });
	expect((await kantor.boundingBox())!.y).toBeLessThan(10);
	await shot(app, 'pemilih-3-sempit');
	await page.keyboard.press('Escape');
	await page.getByRole('banner').getByRole('button', { name: 'Komputer ini' }).click();
	await expect(page.getByRole('button', { name: 'Kembali ke Kantor' })).toBeVisible();
	await shot(app, 'pemilih-4-sempit-komputer');
});

test('the workspace picker tells what waits elsewhere', async ({ app }) => {
	const { page } = app;
	const state = await page.evaluate(
		() =>
			new Promise<{ workspaces: object[]; active: string; theme: string }>((done) => {
				const events = new EventSource('/api/events');
				events.addEventListener('state', (e) => { events.close(); done(JSON.parse(e.data)); });
			})
	);
	const server = { ...state.workspaces[0], host: 'jentera.contoh.id', signed_in: true, connected: true };
	for (const theme of ['dark', 'light']) {
		await page.route('**/api/events', (route) =>
			route.fulfill({
				contentType: 'text/event-stream',
				body: `event: state\ndata: ${JSON.stringify({
					...state,
					theme,
					workspaces: [
						...state.workspaces,
						{ ...server, id: 'a', name: 'Kantor', color: 'teal', pending: 2 },
						{ ...server, id: 'b', name: 'Pribadi', color: 'blue', signed_in: false },
						{ ...server, id: 'c', name: 'Gudang', color: 'green', connected: false },
						{ ...server, id: 'd', name: 'Cabang dengan nama yang panjang sekali', color: 'amber', problem: 'Jentera di workspace ini versi lama.' }
					]
				})}\n\n`
			})
		);
		await page.reload();
		const lokal = page.getByRole('button', { name: 'Workspace Lokal' });
		await expect(lokal).toHaveAttribute('title', '2 izin menunggu di workspace lain');
		await lokal.click();
		for (const name of ['Kantor 2 izin menunggu', 'Pribadi Belum login', 'Gudang Terputus', /^Cabang .* Versi tidak cocok$/]) {
			await expect(page.getByRole('menuitemradio', { name })).toBeVisible();
		}
		await shot(app, `pemilih-5-keadaan-${theme}`);
	}
});
