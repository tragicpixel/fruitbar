import { test, expect } from '@playwright/test';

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
