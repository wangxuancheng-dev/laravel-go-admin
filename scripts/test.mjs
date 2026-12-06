// Runs the frontend tests from the project folder with an upper-case drive.
// On Windows a shell can start node in f:\ rather than F:\ (Git Bash, a VS Code
// workspace); Vitest then loads vite-plus/test under two path spellings and
// every suite fails with "Cannot read properties of undefined (reading 'config')".
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.dirname(path.dirname(fileURLToPath(import.meta.url))).replace(/^[a-z]:/, (d) => d.toUpperCase());
process.chdir(root);
const vp = path.join(root, 'node_modules', 'vite-plus', 'bin', 'vp');
const { status } = spawnSync(process.execPath, [vp, 'test', 'run', ...process.argv.slice(2)], { stdio: 'inherit' });
process.exit(status ?? 1);
