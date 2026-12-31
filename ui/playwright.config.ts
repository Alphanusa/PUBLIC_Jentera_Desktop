import { defineConfig, devices } from '@playwright/test';

/**
 * Drives the app without its window (see headless.go) against a pretend Jentera:
 *   PUBLIC_URL=http://localhost:8080 make mock      in the backend repository
 *   npm run e2e                                      here, after scripts/build prepare
 */
export default defineConfig({
	testDir: 'e2e',
	workers: 1,
	timeout: 120_000,
	forbidOnly: !!process.env.CI,
	globalSetup: './e2e/build.ts',
	use: {
		...devices['Desktop Chrome'],
		viewport: { width: 1440, height: 900 },
		locale: 'id-ID',
		timezoneId: 'Asia/Jakarta',
		colorScheme: 'dark',
		trace: 'retain-on-failure',
		// CHROMIUM is a browser that is installed already.
		launchOptions: { executablePath: process.env.CHROMIUM }
	}
});
