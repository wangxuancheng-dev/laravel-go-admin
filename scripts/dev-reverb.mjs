// Runs the local Reverb server for `npm run dev`. When broadcasting is not set
// to reverb, it idles instead of exiting: concurrently's --kill-others would
// otherwise stop the server, queue and Vite with it.
import { existsSync } from 'node:fs';
import { spawn } from 'node:child_process';

if (existsSync('.env')) {
    process.loadEnvFile('.env');
}

if (process.env.BROADCAST_CONNECTION !== 'reverb') {
    console.log(
        'reverb: BROADCAST_CONNECTION is not "reverb"; not starting. Set it in .env to use local live updates.',
    );
    setInterval(() => {}, 1 << 30);
} else {
    const child = spawn('go', ['run', '.', 'reverb:start', '--debug'], { stdio: 'inherit' });
    for (const signal of ['SIGINT', 'SIGTERM']) {
        process.on(signal, () => child.kill(signal));
    }
    child.on('exit', (code) => process.exit(code ?? 0));
}
