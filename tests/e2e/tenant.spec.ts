import { generateKeyPairSync } from 'node:crypto';

import { admin, choose, expect, signIn, tenantURL, test } from './helpers';

// Each test builds on the workspace the first one opens.
test.describe.configure({ mode: 'serial' });

const owner = { email: 'owner@acme.test', password: 'AcmeSecret1' };
const second = { email: 'second@example.com', password: 'SecondPass1' };

test('an operator opens a workspace and its administrator signs in', async ({ page }) => {
    await signIn(page, admin);
    await page.goto('/platform/tenants/create');
    await page.locator('#code').fill('acme');
    await page.locator('#name').fill('Acme');
    await page.locator('#admin_name').fill('Owner');
    await page.locator('#admin_email').fill(owner.email);
    await page.locator('#admin_password').fill(owner.password);
    await page.getByRole('button', { name: 'Create tenant' }).click();
    await expect(page).toHaveURL(/\/platform\/tenants(\/\d+)?$/);

    await signIn(page, owner, tenantURL);
    await expect(page).toHaveURL(`${tenantURL}/admin/dashboard`);
});

test('a wallet adjustment waits for a second operator, who gets there from the notification', async ({
    page,
    browser,
}) => {
    await signIn(page, admin);
    await page.goto('/platform/users/create');
    await page.locator('#name').fill('Second');
    await page.locator('#email').fill(second.email);
    await page.locator('#password').fill(second.password);
    await page.getByLabel('Administrator').click();
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page).toHaveURL(/\/platform\/users$/);

    await page.goto('/platform/settings');
    const approvals = page.locator('form').filter({ has: page.locator('#approvals_required') });
    await approvals.locator('#approvals_required').click();
    await approvals.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Settings saved.')).toBeVisible();

    await page.goto('/platform/tenants/1/wallet');
    await page.locator('#amount').fill('25');
    await page.locator('#reason').fill('Opening balance');
    await page.getByRole('button', { name: 'Post adjustment' }).click();
    await page.goto('/platform/approvals');
    await expect(page.getByRole('button', { name: 'Cancel request' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Approve' })).toHaveCount(0);

    const context = await browser.newContext();
    const other = await context.newPage();
    await signIn(other, second);
    await other.goto('/platform/notifications');
    await other.getByRole('link', { name: /Approval needed/ }).click();
    await expect(other).toHaveURL(/\/platform\/approvals$/);
    await other.getByRole('button', { name: 'Approve' }).click();
    await other.getByRole('dialog').getByRole('button', { name: 'Approve' }).click();
    await expect(other.getByRole('cell', { name: 'Approved' })).toBeVisible();
    await context.close();

    await page.goto('/platform/tenants/1/wallet');
    await expect(page.getByRole('cell', { name: 'Opening balance' })).toBeVisible();
});

test('the daily statement switch is off, and stays on once turned on', async ({ page }) => {
    await signIn(page, owner, tenantURL);
    await page.goto(`${tenantURL}/admin/payments/statements`);
    const daily = page.getByRole('switch', { name: 'Match every day' });
    await expect(daily).not.toBeChecked();
    await daily.click();
    await expect(page.getByText('Settings saved.')).toBeVisible();
    await page.reload();
    await expect(daily).toBeChecked();
});

test('a visitor pays by a method the workspace set up and is sent to Alipay', async ({ page, browser }) => {
    const keys = generateKeyPairSync('rsa', {
        modulusLength: 2048,
        publicKeyEncoding: { type: 'spki', format: 'pem' },
        privateKeyEncoding: { type: 'pkcs8', format: 'pem' },
    });
    await signIn(page, owner, tenantURL);

    await page.goto(`${tenantURL}/admin/payments/credentials`);
    await page.getByRole('button', { name: 'Add credential' }).click();
    const dialog = page.getByRole('dialog');
    await dialog.locator('#name').fill('Alipay test');
    await choose(dialog, 'Provider', 'alipay');
    await page.locator('#cred-app_id').fill('2021000000000001');
    await page.locator('#cred-private_key').fill(keys.privateKey);
    await page.locator('#cred-platform_public_key').fill(keys.publicKey);
    await page.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByRole('cell', { name: 'Alipay test' })).toBeVisible();

    await page.goto(`${tenantURL}/admin/payments/products`);
    await page.getByRole('button', { name: 'Add product' }).click();
    await dialog.locator('#name').fill('Alipay web');
    await choose(dialog, 'Provider', 'alipay');
    await choose(dialog, 'Credential', /Alipay test/);
    await choose(dialog, 'Currency', /CNY/);
    await dialog.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByRole('cell', { name: 'Alipay web' })).toBeVisible();

    await page.goto(`${tenantURL}/admin/payments/collect-methods`);
    await page
        .getByRole('row', { name: /Alipay web/ })
        .getByRole('switch')
        .click();
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.locator('[data-sonner-toast], [role=status]').first()).toBeVisible();

    const visitor = await browser.newPage();
    let sentTo: URL | undefined;
    await visitor.route(/alipay\.com/, (route) => {
        sentTo = new URL(route.request().url());
        return route.fulfill({ body: 'Cashier' });
    });
    await visitor.goto(`${tenantURL}/pay`);
    await visitor.getByRole('group').getByText('Alipay web').click();
    await visitor.getByLabel('Amount').fill('12');
    await visitor.getByLabel(/user ID/).fill('order-1');
    await visitor.getByRole('button', { name: /^Pay/ }).click();
    await expect(visitor.getByText('Cashier')).toBeVisible();
    expect(sentTo?.searchParams.get('biz_content')).toContain('"total_amount":"12.00"');

    await page.goto(`${tenantURL}/admin/payments`);
    await expect(page.getByRole('row', { name: /alipay/i }).filter({ hasText: '12' })).toBeVisible();
});

test('Chrome can install the workspace’s site', async ({ page }) => {
    await page.goto(`${tenantURL}/members/login`);
    await expect(page).toHaveTitle('Member sign in · Acme');
    const chrome = await page.context().newCDPSession(page);
    const { url, errors } = await chrome.send('Page.getAppManifest');
    expect(url).toBe(`${tenantURL}/manifest.webmanifest`);
    expect(errors).toEqual([]);
    const { installabilityErrors } = await chrome.send('Page.getInstallabilityErrors');
    // Every test runs in an incognito window, which never installs anything.
    expect(installabilityErrors.map((error) => error.errorId).filter((id) => id !== 'in-incognito')).toEqual([]);
});

test('a workspace masks its members’ phones, and shows one to who may see it', async ({ page }) => {
    await signIn(page, owner, tenantURL);
    await page.goto(`${tenantURL}/admin/members`);
    await page.getByRole('button', { name: 'Add member' }).click();
    await page.locator('#name').fill('Jane');
    await page.locator('#phone').fill('13812345678');
    await page.getByRole('button', { name: 'Create', exact: true }).click();
    const row = page.getByRole('row', { name: /Jane/ });
    await expect(row).toContainText('13812345678');

    await page.goto(`${tenantURL}/admin/settings`);
    const mask = page.locator('#mask_phone');
    await mask.click();
    await page.locator('form', { has: mask }).getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Settings saved.')).toBeVisible();

    await page.goto(`${tenantURL}/admin/members`);
    await expect(row).toContainText('138****5678');
    await row.getByRole('button', { name: 'Show in full' }).click();
    await expect(row).toContainText('13812345678');
});
