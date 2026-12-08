import { test, expect } from '@playwright/test';

async function login(page) {
  await page.goto('/');
  await page.getByLabel('Username', { exact: true }).fill('admin');
  await page.getByLabel('Password', { exact: true }).fill('DemoAdmin1!');
  await page.getByRole('button', { name: 'Log in', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Products', exact: true })).toBeVisible();
}

test('rejects incomplete owner numbers while allowing an intentionally empty filter', async ({ page }) => {
  await login(page);
  await page.getByRole('link', { name: 'Orders', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Orders', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Refresh list', exact: true })).toBeEnabled();
  const queries = [];
  page.on('request', request => {
    if (request.method() === 'GET' && new URL(request.url()).pathname === '/api/orders') queries.push(new URL(request.url()).search);
  });
  const owner = page.getByLabel('Owner ID', { exact: true });
  for (const incomplete of ['1e', '-']) {
    await owner.fill('');
    await owner.pressSequentially(incomplete);
    expect(await owner.evaluate(input => input.validity.badInput)).toBe(true);
    await page.getByRole('button', { name: 'Apply filters', exact: true }).click();
    await expect(owner).toBeFocused();
    await expect(owner).toHaveAttribute('aria-invalid', 'true');
    await expect(owner).toHaveAccessibleDescription('Owner ID must be a positive integer.');
    expect(queries).toHaveLength(0);
  }
  await owner.fill('1');
  const [filtered] = await Promise.all([
    page.waitForResponse(response => new URL(response.url()).pathname === '/api/orders'),
    page.getByRole('button', { name: 'Apply filters', exact: true }).click(),
  ]);
  expect(filtered.status()).toBe(200);
  expect(new URL(filtered.url()).searchParams.get('owner_id')).toBe('1');
  await expect(owner).not.toHaveAttribute('aria-invalid');
  await owner.fill('');
  const [unfiltered] = await Promise.all([
    page.waitForResponse(response => new URL(response.url()).pathname === '/api/orders'),
    page.getByRole('button', { name: 'Apply filters', exact: true }).click(),
  ]);
  expect(unfiltered.status()).toBe(200);
  expect(new URL(unfiltered.url()).searchParams.has('owner_id')).toBe(false);
  await expect(page.getByRole('alert')).toHaveCount(0);
});

test('Clear filters resets incomplete owner numbers before applying again', async ({ page }) => {
  await login(page);
  await page.getByRole('link', { name: 'Orders', exact: true }).click();
  await expect(page.getByRole('button', { name: 'Refresh list', exact: true })).toBeEnabled();
  const owner = page.getByLabel('Owner ID', { exact: true });
  // The second pass also clears when the URL already contains the default filters.
  for (const incomplete of ['1e', '-']) {
    await owner.pressSequentially(incomplete);
    expect(await owner.evaluate(input => input.validity.badInput)).toBe(true);
    await page.getByRole('button', { name: 'Apply filters', exact: true }).click();
    await expect(owner).toHaveAccessibleDescription('Owner ID must be a positive integer.');

    for (const action of ['Clear filters', 'Apply filters']) {
      const [response] = await Promise.all([
        page.waitForResponse(response => response.request().method() === 'GET' && new URL(response.url()).pathname === '/api/orders'),
        page.getByRole('button', { name: action, exact: true }).click(),
      ]);
      expect(response.status()).toBe(200);
      expect(new URL(response.url()).searchParams.has('owner_id')).toBe(false);
      await expect(page.getByRole('button', { name: 'Refresh list', exact: true })).toBeEnabled();
      await expect(owner).toHaveValue('');
      expect(await owner.evaluate(input => input.validity.badInput)).toBe(false);
      await expect(owner).not.toHaveAttribute('aria-invalid');
      await expect(owner).not.toHaveAccessibleDescription('Owner ID must be a positive integer.');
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
