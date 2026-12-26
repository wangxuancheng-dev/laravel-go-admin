import { createHmac } from 'node:crypto';

import { test as base, expect, type Locator, type Page } from '@playwright/test';

import { port } from '../../playwright.config';

export const admin = { email: 'admin@example.com', password: 'Admin123' };
export const tenantURL = `http://acme.localhost:${port}`;

/** A test also fails when a page throws an error nobody caught. */
export const test = base.extend<{ pageErrors: void }>({
    pageErrors: [
        async ({ context }, use) => {
            const errors: Error[] = [];
            context.on('weberror', (error) => errors.push(error.error()));
            await use();
            expect(errors).toEqual([]);
        },
        { auto: true },
    ],
});
export { expect };

export async function submitSignIn(page: Page, account: { email: string; password: string }, host = '') {
    await page.goto(`${host}/login`);
    await page.getByLabel('Email').fill(account.email);
    await page.getByLabel('Password', { exact: true }).fill(account.password);
    await page.getByRole('button', { name: 'Sign in', exact: true }).click();
}

export async function signIn(page: Page, account: { email: string; password: string }, host = '') {
    await submitSignIn(page, account, host);
    await expect(page).toHaveURL(/\/(admin|platform)\/dashboard$/);
}

export async function signOut(page: Page, account: { email: string }) {
    await page.getByRole('button', { name: account.email }).click();
    // Wait from before the click: a passkey may leave the sign-in page at once.
    await Promise.all([
        page.waitForURL(/\/login$/, { waitUntil: 'commit' }),
        page.getByRole('menuitem', { name: 'Log out' }).click(),
    ]);
}

/** Picks an option of a select field in form by its label. */
export async function choose(form: Locator, field: string, option: string | RegExp) {
    await form.getByLabel(field, { exact: true }).click();
    await form.page().getByRole('option', { name: option }).click();
}

/** The authenticator app's current code for a base32 secret (RFC 6238). */
export function totp(secret: string) {
    const bits = secret
        .replace(/[\s=]/g, '')
        .split('')
        .map((char) => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(char).toString(2).padStart(5, '0'))
        .join('');
    const key = Buffer.from((bits.match(/.{8}/g) ?? []).map((byte) => parseInt(byte, 2)));
    const counter = Buffer.alloc(8);
    counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000)));
    const hash = createHmac('sha1', key).update(counter).digest();
    const code = hash.readUInt32BE(hash[hash.length - 1] & 15) & 0x7fffffff;
    return String(code % 1_000_000).padStart(6, '0');
}
