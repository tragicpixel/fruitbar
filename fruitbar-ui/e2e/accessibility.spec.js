import { test, expect } from '@playwright/test';

async function login(page) {
  await page.goto('/');
  await page.getByLabel('Username', { exact: true }).fill('admin');
  await page.getByLabel('Password', { exact: true }).fill('DemoAdmin1!');
  await page.getByRole('button', { name: 'Log in', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Products', exact: true })).toBeVisible();
}

test('rejects a malformed account in the URL and clears it to All accounts', async ({ page }) => {
  await login(page);
  const orderQueries = [];
  const accountLookups = [];
  page.on('request', request => {
    if (request.method() !== 'GET') return;
    const url = new URL(request.url());
    if (url.pathname === '/api/orders') orderQueries.push(url.search);
    if (url.pathname === '/api/users/accounts' && url.searchParams.has('id')) accountLookups.push(url.searchParams.get('id'));
  });
  await page.goto('/orders?owner_id=1e');
  const account = page.getByRole('combobox', { name: 'Account', exact: true });
  await expect(account).toBeEnabled();
  await expect(page.getByRole('alert')).toHaveText('Choose a valid account.');
  await page.getByRole('button', { name: 'Apply filters', exact: true }).click();
  await expect(account).toBeFocused();
  await expect(account).toHaveAttribute('aria-invalid', 'true');
  await expect(account).toHaveAccessibleDescription('Choose a valid account.');
  expect(orderQueries).toHaveLength(0);
  expect(accountLookups).not.toContain('1e');

  const [unfiltered] = await Promise.all([
    page.waitForResponse(response => response.request().method() === 'GET' && new URL(response.url()).pathname === '/api/orders'),
    page.getByRole('button', { name: 'Clear filters', exact: true }).click(),
  ]);
  expect(unfiltered.status()).toBe(200);
  expect(new URL(unfiltered.url()).searchParams.has('owner_id')).toBe(false);
  await expect(account).toHaveValue('');
  await expect(account.locator('option:checked')).toHaveText('All accounts');
  await expect(account).not.toHaveAttribute('aria-invalid');
  await expect(page.getByRole('alert')).toHaveCount(0);
});

test('Clear filters resets account selection and search even when filters were never applied', async ({ page }) => {
  await login(page);
  await page.getByRole('link', { name: 'Orders', exact: true }).click();
  await expect(page.getByRole('button', { name: 'Refresh list', exact: true })).toBeEnabled();
  const account = page.getByRole('combobox', { name: 'Account', exact: true });
  const search = page.getByRole('searchbox', { name: 'Search accounts', exact: true });
  // The second pass clears picker state without changing the already-default URL.
  for (const name of ['customer', 'employee']) {
    await search.fill(name);
    const [accounts] = await Promise.all([
      page.waitForResponse(response => new URL(response.url()).pathname === '/api/users/accounts' && new URL(response.url()).searchParams.get('q') === name),
      page.getByRole('button', { name: 'Find accounts', exact: true }).click(),
    ]);
    expect(accounts.status()).toBe(200);
    await account.selectOption({ label: name });
    await expect(account.locator('option:checked')).toHaveText(name);
    expect(new URL(page.url()).searchParams.has('owner_id')).toBe(false);

    for (const action of ['Clear filters', 'Apply filters']) {
      const [response] = await Promise.all([
        page.waitForResponse(response => response.request().method() === 'GET' && new URL(response.url()).pathname === '/api/orders'),
        page.getByRole('button', { name: action, exact: true }).click(),
      ]);
      expect(response.status()).toBe(200);
      expect(new URL(response.url()).searchParams.has('owner_id')).toBe(false);
      await expect(page.getByRole('button', { name: 'Refresh list', exact: true })).toBeEnabled();
      await expect(account).toHaveValue('');
      await expect(account.locator('option:checked')).toHaveText('All accounts');
      await expect(search).toHaveValue('');
      await expect(account).not.toHaveAttribute('aria-invalid');
      await expect(account).not.toHaveAccessibleDescription('Choose a valid account.');
      await expect(page.getByRole('alert')).toHaveCount(0);
    }
  }
});

test('clears the password mismatch when the password is corrected to match confirmation', async ({ page }) => {
  await login(page);
  await page.getByRole('link', { name: 'Users', exact: true }).click();
  await page.getByRole('link', { name: 'Create user', exact: true }).click();
  let writes = 0;
  // This is a client-validation test; even a regression must not create an account.
  await page.route('**/api/users', route => {
    if (route.request().method() !== 'POST') return route.continue();
    writes++;
    return route.abort('blockedbyclient');
  });
  await page.getByLabel('Username', { exact: true }).fill('browser-validation-only');
  await page.getByLabel('Password', { exact: true }).fill('Password1!');
  const confirmation = page.getByLabel('Confirm password', { exact: true });
  await confirmation.fill('Different1!');
  await page.getByRole('button', { name: 'Create user', exact: true }).click();
  await expect(confirmation).toBeFocused();
  await expect(confirmation).toHaveAccessibleDescription('Passwords must match.');
  await page.getByLabel('Password', { exact: true }).fill('Different1!');
  await expect(confirmation).not.toHaveAttribute('aria-invalid');
  await expect(confirmation).not.toHaveAccessibleDescription('Passwords must match.');
  await expect(page.getByRole('alert')).toHaveCount(0);
  expect(writes).toBe(0);
});

test('keyboard focus, field errors, and tables remain usable at 320px', async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 320, height: 740 });
  await page.goto('/');
  await page.keyboard.press('Tab');
  const username = page.getByLabel('Username', { exact: true });
  await expect(username).toBeFocused();
  await expect(username).toHaveCSS('outline-style', 'solid');
  await username.fill('admin');
  await page.keyboard.press('Tab');
  await expect(page.getByLabel('Password', { exact: true })).toBeFocused();
  await page.keyboard.type('DemoAdmin1!');
  await page.keyboard.press('Tab');
  await expect(page.getByRole('button', { name: 'Log in', exact: true })).toBeFocused();
  await page.keyboard.press('Enter');

  for (const title of ['Products', 'Users', 'Orders']) {
    await page.getByRole('link', { name: title, exact: true }).click();
    await expect(page.getByRole('heading', { name: title, exact: true })).toBeVisible();
    const table = page.getByRole('table', { name: `${title} list` });
    await expect(table.getByRole('columnheader', { name: 'ID', exact: true })).toHaveAttribute('scope', 'col');
    await expect(table.getByRole('rowheader').first()).toHaveAttribute('scope', 'row');
    const region = page.getByRole('region', { name: `${title} table` });
    await region.focus();
    await page.keyboard.press('ArrowRight');
    await expect.poll(() => region.evaluate(element => element.scrollLeft)).toBeGreaterThan(0);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    if (title === 'Orders') {
      await expect(page.getByRole('combobox', { name: 'Account', exact: true })).toBeEnabled();
      await page.screenshot({ path: testInfo.outputPath('mobile-account-filter.png'), fullPage: true });
    }
  }

  await page.getByRole('link', { name: 'Products', exact: true }).click();
  await page.getByRole('link', { name: 'Create product', exact: true }).click();
  await page.getByRole('button', { name: 'Create product', exact: true }).click();
  const name = page.getByLabel('Name', { exact: true });
  await expect(name).toBeFocused();
  await expect(name).toHaveAttribute('aria-invalid', 'true');
  await expect(name).toHaveAccessibleDescription('Enter a name.');
  await expect(page.getByLabel('Price ($)', { exact: true })).toHaveAccessibleDescription(/Price must be between/);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await page.screenshot({ path: testInfo.outputPath('mobile-field-errors.png'), fullPage: true });
});
