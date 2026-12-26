import { admin, expect, signIn, signOut, submitSignIn, test, totp } from './helpers';

test('a wrong password is refused and the right one opens the page asked for', async ({ page }) => {
    await page.goto('/platform/tenants');
    await expect(page).toHaveURL(/\/login$/);

    await submitSignIn(page, { ...admin, password: 'Wrong1234' });
    await expect(page.locator('form')).toContainText(/credentials|incorrect/i);
    await expect(page).toHaveURL(/\/login$/);

    // Back to the page that asked for the sign-in.
    await submitSignIn(page, admin);
    await expect(page).toHaveURL(/\/platform\/tenants$/);
});

test('two-factor sign-in takes an app code or an unused recovery code', async ({ page }) => {
    const demo = { email: 'demo@example.com', password: 'Demo1234' };
    await signIn(page, demo);
    await page.goto('/platform/profile');
    await page.getByRole('link', { name: 'Enable two-factor' }).click();
    const secret = await page.locator('code').innerText();
    const recovery = await page.locator('ul.font-mono li').first().innerText();
    await page.getByLabel('Authentication code').fill(totp(secret));
    await page.getByLabel('I saved my recovery codes.').click();
    await page.getByRole('button', { name: 'Confirm' }).click();
    await expect(page.getByRole('button', { name: 'Disable two-factor' })).toBeVisible();

    const code = page.getByLabel('Authentication code');
    const verify = page.getByRole('button', { name: 'Verify' });
    await signOut(page, demo);
    await submitSignIn(page, demo);
    await expect(page).toHaveURL(/\/two-factor\/challenge$/);
    await code.fill('abcdef');
    await verify.click();
    await expect(code).toHaveAttribute('aria-invalid', 'true');
    await code.fill(recovery);
    await verify.click();
    await expect(page).toHaveURL(/\/platform\/dashboard$/);

    await signOut(page, demo);
    await submitSignIn(page, demo);
    await code.fill(recovery);
    await verify.click();
    await expect(code).toHaveAttribute('aria-invalid', 'true');
});

test('a passkey added in the profile signs in without typing anything', async ({ page }) => {
    const cdp = await page.context().newCDPSession(page);
    await cdp.send('WebAuthn.enable');
    await cdp.send('WebAuthn.addVirtualAuthenticator', {
        options: {
            protocol: 'ctap2',
            transport: 'internal',
            hasResidentKey: true,
            hasUserVerification: true,
            isUserVerified: true,
            automaticPresenceSimulation: true,
        },
    });
    await signIn(page, admin);
    await page.goto('/platform/profile');
    await page.locator('#passkey_current_password').fill(admin.password);
    await page.getByRole('button', { name: 'Add passkey' }).click();
    await expect(page.getByText('No passkeys yet.')).toBeHidden();

    await signOut(page, admin);
    // The sign-in page offers it by itself, and the virtual device accepts.
    await expect(page).toHaveURL(/\/platform\/dashboard$/);

    // Back to the page that asked for the sign-in.
    // Leave first: a dashboard request still under way would bring the session cookie back.
    await page.goto('about:blank');
    await page.context().clearCookies();
    // The passkey may leave the sign-in page before its address can be checked.
    const landed = await page.goto('/platform/tenants');
    expect(landed?.url()).toMatch(/\/login$/);
    await expect(page).toHaveURL(/\/platform\/tenants$/);
});
