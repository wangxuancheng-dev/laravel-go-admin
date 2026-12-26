// Serves the built app for the browser tests, with tenancy on and a new SQLite
// database. It runs in a temporary folder outside the project: the framework
// takes the nearest folder with a go.mod as its root, and from there would read
// .env and write to the development storage.
import { spawn, spawnSync } from 'node:child_process';
import { cpSync, existsSync, mkdirSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.dirname(path.dirname(fileURLToPath(import.meta.url)));

if (!existsSync(path.join(root, 'public', 'build', 'manifest.json'))) {
    console.error('Run "npm run build" first.');
    process.exit(1);
}

const home = path.join(tmpdir(), 'laravel-go-admin-e2e');
const app = path.join(home, process.platform === 'win32' ? 'server.exe' : 'server');
rmSync(home, { recursive: true, force: true });
mkdirSync(path.join(home, 'storage'), { recursive: true });
cpSync(path.join(root, 'public'), path.join(home, 'public'), {
    recursive: true,
    filter: (file) => path.basename(file) !== 'hot',
});

const env = {
    ...process.env,
    APP_ENV: 'local',
    APP_KEY: 'base64:MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=',
    APP_URL: `http://platform.localhost:${process.env.SERVER_PORT}`,
    SERVER_HOST: '127.0.0.1',
    LOG_LEVEL: 'error',
    DATABASE_URL: `sqlite:${path.join(home, 'storage', 'database.sqlite').replaceAll('\\', '/')}`,
    TENANCY_ENABLED: 'true',
    PLATFORM_HOST: 'platform.localhost',
    TENANCY_BASE_DOMAIN: 'localhost',
    SESSION_DRIVER: 'memory',
    CACHE_STORE: 'database',
    QUEUE_CONNECTION: 'sync',
    MAIL_MAILER: 'log',
};

for (const [cwd, command, ...args] of [
    [root, 'go', 'build', '-o', app, '.'],
    [home, app, 'migrate', '--force', '-n'],
    [home, app, 'db:seed', '-n'],
]) {
    const { status } = spawnSync(command, args, { cwd, env, stdio: 'inherit' });
    if (status !== 0) process.exit(status ?? 1);
}

const server = spawn(app, ['serve'], { cwd: home, env, stdio: 'inherit' });
server.on('exit', (code) => process.exit(code ?? 1));
for (const signal of ['SIGINT', 'SIGTERM']) process.on(signal, () => server.kill());
