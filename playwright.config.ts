import { defineConfig } from '@playwright/test';

export const port = 8123;

export default defineConfig({
    testDir: 'tests/e2e',
    outputDir: 'storage/e2e/results',
    // The tests share one server and database.
    workers: 1,
    forbidOnly: Boolean(process.env.CI),
    reporter: 'list',
    use: {
        baseURL: `http://platform.localhost:${port}`,
        channel: 'chrome',
        locale: 'en-US',
        trace: 'retain-on-failure',
        screenshot: 'only-on-failure',
    },
    webServer: {
        command: 'node scripts/e2e-server.mjs',
        env: { SERVER_PORT: String(port) },
        url: `http://127.0.0.1:${port}/up`,
        timeout: 300_000,
        // Never test against a server that is not this throwaway one.
        reuseExistingServer: false,
        stderr: 'pipe',
    },
});
