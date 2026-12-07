// Points package-lock.json's tarball URLs at registry.npmjs.org. npm swaps that
// host for the registry each machine configures (replace-registry-host, on by
// default), so a mirror stays a local choice; a mirror's URL in the lock file
// is fetched as written, by CI and everyone else too.
//
//   npm run lock:normalize            rewrite known mirrors after `npm install`
//   node scripts/normalize-lock.mjs --check   fail when any other host remains (CI)
import { readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const OFFICIAL = 'https://registry.npmjs.org/';
// Mirrors that keep npmjs.org's path layout, so only the host changes.
const MIRRORS = ['https://registry.npmmirror.com/', 'https://registry.npm.taobao.org/'];

const lockPath = path.join(path.dirname(path.dirname(fileURLToPath(import.meta.url))), 'package-lock.json');
const check = process.argv.includes('--check');

let text = readFileSync(lockPath, 'utf8');
if (!check) {
    const before = text;
    for (const mirror of MIRRORS) text = text.replaceAll(mirror, OFFICIAL);
    if (text !== before) writeFileSync(lockPath, text);
}

const foreign = Object.entries(JSON.parse(text).packages ?? {})
    .map(([name, entry]) => [name, entry.resolved])
    .filter(([, resolved]) => /^https?:\/\//.test(resolved ?? '') && !resolved.startsWith(OFFICIAL));

if (foreign.length > 0) {
    console.error(`package-lock.json has ${foreign.length} package(s) resolved outside ${OFFICIAL}:`);
    for (const [name, resolved] of foreign.slice(0, 10)) console.error(`  ${name}: ${resolved}`);
    console.error(
        check
            ? 'Run `npm run lock:normalize` and commit package-lock.json.'
            : 'These hosts are not known mirrors; point them at registry.npmjs.org by hand.',
    );
    process.exit(1);
}
console.log(
    check
        ? 'package-lock.json resolves every package from registry.npmjs.org.'
        : 'package-lock.json now points at registry.npmjs.org.',
);
