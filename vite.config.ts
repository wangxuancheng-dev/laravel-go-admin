import inertia from '@inertiajs/vite';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import laravel from 'laravel-vite-plugin';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig, lazyPlugins } from 'vite-plus';

// Vitest resolves Vite config with command "serve", which laravel-vite-plugin
// rejects in CI. Tests are not the HMR server — allow them to boot.
if (process.env.VITEST) {
    process.env.LARAVEL_BYPASS_ENV_CHECK = '1';
}

const rootDir = path.dirname(fileURLToPath(import.meta.url));

export default defineConfig({
    lint: {
        // docs/ is a separate VitePress package (own node_modules / lockfile).
        ignorePatterns: ['public/**', 'bootstrap/ssr/**', 'storage/**', 'docs/**'],
        options: { denyWarnings: true, typeAware: true, typeCheck: true },
    },
    fmt: {
        printWidth: 120,
        tabWidth: 4,
        singleQuote: true,
        ignorePatterns: ['**/*.md', 'resources/views/**', 'docs/**'],
        // The locale table mixes sentence keys with identifiers; quote every
        // key so English UI strings look uniform.
        overrides: [{ files: ['**/locales/catalog.ts'], options: { quoteProps: 'consistent' } }],
    },
    resolve: {
        alias: {
            '@': path.resolve(rootDir, 'resources/js'),
        },
    },
    plugins: lazyPlugins(() => [
        laravel({
            input: ['resources/css/app.css', 'resources/js/app.tsx'],
            refresh: false,
            detectTls: false,
        }),
        // The SSR server has a /shutdown route anyone who reaches it may call, so
        // it listens on this machine only; the Docker image opens it to its own network.
        inertia({ ssr: { host: process.env.SSR_HOST || '127.0.0.1' } }),
        // The SSR bundle runs where there is no node_modules.
        { name: 'bundle-ssr', apply: 'build', config: () => ({ ssr: { noExternal: true } }) },
        react(),
        tailwindcss(),
    ]),
    test: {
        environment: 'jsdom',
        include: ['resources/js/**/*.test.{ts,tsx}'],
    },
    server: {
        host: 'localhost',
        watch: { ignored: ['**/storage/**'] },
    },
});
