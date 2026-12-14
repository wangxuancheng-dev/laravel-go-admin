#!/usr/bin/env node
import { spawnSync } from 'node:child_process';
import { createInterface } from 'node:readline';
import { readFileSync, existsSync } from 'node:fs';

async function readStdin() {
    const lines = [];
    for await (const line of createInterface({ input: process.stdin })) {
        lines.push(line);
    }
    return lines.join('\n');
}

function run(command, args, options = {}) {
    return spawnSync(command, args, {
        encoding: 'utf8',
        shell: process.platform === 'win32',
        ...options,
    });
}

function allow() {
    process.stdout.write(JSON.stringify({ permission: 'allow' }));
}

function deny(agentMessage, userMessage) {
    process.stdout.write(
        JSON.stringify({
            permission: 'deny',
            agent_message: agentMessage,
            user_message: userMessage,
        }),
    );
}

function stagedFiles() {
    const result = run('git', ['diff', '--cached', '--name-only', '--diff-filter=ACM']);
    if (result.error || result.status !== 0) {
        return [];
    }
    return (result.stdout || '')
        .split(/\r?\n/)
        .map((line) => line.trim())
        .filter(Boolean);
}

function needsGofmt(file) {
    const source = readFileSync(file, 'utf8').replace(/\r\n/g, '\n').replace(/\r/g, '\n');
    const formatted = run('gofmt', [], { input: source });
    if (formatted.error || formatted.status !== 0) {
        return false;
    }
    return formatted.stdout !== source;
}

const raw = await readStdin();
let payload = {};
try {
    payload = JSON.parse(raw || '{}');
} catch {
    allow();
    process.exit(0);
}

const command = String(payload.command ?? '');
if (!/\bgit(?:\.exe)?\s+commit\b/i.test(command)) {
    allow();
    process.exit(0);
}

const staged = stagedFiles().filter((file) => existsSync(file));
const badGo = staged.filter((file) => file.endsWith('.go') && needsGofmt(file));
if (badGo.length > 0) {
    deny(
        `gofmt failed on staged files. Run gofmt -w on:\n${badGo.join('\n')}\nThen stage and commit again.`,
        'Commit blocked: staged Go files need gofmt.',
    );
    process.exit(0);
}

// Vite Plus targets only — skip docs site, lockfiles, and Node .mjs hook scripts.
const frontend = staged.filter((file) => {
    if (file.includes(`${'node_modules'}/`) || file.startsWith('docs/')) {
        return false;
    }
    if (/(?:^|\/)package(?:-lock)?\.json$/i.test(file)) {
        return false;
    }
    return /\.(?:jsx?|tsx?|cjs|cts|css|json|mdx)$/i.test(file);
});
if (frontend.length > 0) {
    const check = run('npm', ['run', 'check', '--', ...frontend]);
    if (!check.error && check.status !== 0) {
        const detail = [check.stdout, check.stderr].filter(Boolean).join('\n').trim();
        deny(
            `Frontend check failed on staged files. Run npm run check:fix -- ${frontend.join(' ')}, then stage and commit again.\n${detail}`,
            'Commit blocked: staged frontend files failed formatting/lint.',
        );
        process.exit(0);
    }
}

allow();
