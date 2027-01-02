import { connect, expect, test } from './app.ts';

test('a workspace on a server tells when an agent is done, unless that is turned off', async ({ app }) => {
	const { page } = app;
	await app.add('Kantor', 'admin');
	await app.open('Kantor');
	const ask = <T>(method: string, path: string, body?: unknown) => app.ask<T>('Kantor', method, path, body);
	const name = `kabar-${Date.now()}`;
	const server_id = await connect(app, name);
	const account = await ask<{ id: string }>('POST', 'ai/accounts', { provider: 'claude', label: name, server_ids: [server_id], max_sessions: 5 });
	const login = await ask<{ id: string }>('POST', `ai/accounts/${account.id}/login`, { server_id, restart: true });
	const reaches = (path: string, state: string, of: (data: any) => string) =>
		expect.poll(async () => of(await ask('GET', path)), { timeout: 30_000 }).toBe(state);
	await reaches(`ai/logins/${login.id}`, 'waiting_browser', (l) => l.status);
	await ask('POST', `ai/logins/${login.id}/code`, { code: 'benar' });
	await reaches(`ai/logins/${login.id}`, 'succeeded', (l) => l.status);

	const sessions: string[] = [];
	const start = async (prompt: string) => {
		const { id } = await ask<{ id: string }>('POST', 'ai/runs', { server_id, account_id: account.id, working_directory: '/home/jentera', prompt });
		sessions.push(id);
		return id;
	};
	const told = () => app.lines.filter((line) => line.startsWith('notifikasi '));
	await start('satu');
	await expect.poll(told, { timeout: 30_000 }).toEqual(['notifikasi Agent selesai di Kantor']);

	await page.getByRole('banner').getByRole('button', { name: 'Komputer ini' }).click();
	await page.getByRole('button', { name: 'Pengaturan aplikasi' }).click();
	const choice = page.getByRole('switch', { name: 'Beri tahu saat AI selesai bekerja atau gagal' });
	await expect(choice).toBeChecked();
	if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/pengaturan-aplikasi.png` });
	await choice.click();
	await expect(choice).toBeChecked({ checked: false });
	await reaches(`sessions/${await start('dua')}`, 'idle', (s) => s.agent.state);
	// What needs the user is another choice, and it arrives after the end of the second agent.
	await start('TANYA');
	await expect.poll(told, { timeout: 30_000 }).toEqual(['notifikasi Agent selesai di Kantor', 'notifikasi Agent menunggu jawaban di Kantor']);
	// A question that stays open would greet the tests after this one.
	for (const id of sessions) await ask('POST', `sessions/${id}/terminate`);
});
