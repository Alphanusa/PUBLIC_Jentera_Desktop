import { expect, test } from './app.ts';

test('GitHub for Lokal is connected in the browser of this computer', async ({ app }) => {
	const { page } = app;
	const lokal = page.frameLocator('[title="Workspace Lokal"]');
	await lokal.getByRole('link', { name: 'Koneksi', exact: true }).click();
	await lokal.getByRole('button', { name: 'Hubungkan GitHub' }).click();
	await lokal.getByRole('radio', { name: 'Organisasi' }).check();
	await lokal.getByLabel('Nama organisasi').fill('contoh');
	await lokal.getByRole('button', { name: 'Lanjut ke GitHub' }).click();
	await expect(lokal.getByText('Lanjutkan di browser')).toBeVisible();

	// That browser has nothing of the app but the address. GitHub itself is not asked here.
	const browser = await page.context().browser()!.newContext();
	const outside = await browser.newPage();
	let form: URLSearchParams | undefined;
	let origin: string | undefined;
	await browser.route('https://github.com/**', async (route) => {
		form = new URLSearchParams(route.request().postData() ?? '');
		origin = (await route.request().allHeaders()).origin;
		await route.fulfill({ contentType: 'text/html', body: '<h1>GitHub</h1>' });
	});
	const address = new URL(await app.said('browser'));
	await outside.goto(address.href);
	await expect(outside.getByRole('heading', { name: 'GitHub', exact: true })).toBeVisible();
	expect(outside.url()).toBe(`https://github.com/organizations/contoh/settings/apps/new${address.search}`);
	expect(origin).toBe(address.origin);
	expect(JSON.parse(form!.get('manifest')!)).toMatchObject({ public: false, redirect_url: `${address.origin}/koneksi/github`, default_permissions: { contents: 'write' } });

	// Without the state, the address that GitHub returns to does nothing.
	expect((await outside.goto(`${address.origin}/koneksi/github?code=x&state=y`))!.status()).toBe(400);
	await expect(outside.getByRole('heading', { name: 'Halaman ini sudah tidak berlaku' })).toBeVisible();
	await browser.close();
});
