import { test, expect } from './fixtures.js';

async function login(page, baseURL) {
  await page.goto(baseURL);
  await page.getByLabel('Username', { exact: true }).fill('admin');
  await page.getByLabel('Password', { exact: true }).fill('DemoAdmin1!');
  await page.getByRole('button', { name: 'Log in', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Products', exact: true })).toBeVisible();
}

test('two sessions cannot silently overwrite each other’s product edits', async ({ page, browser, baseURL, records }) => {
  await login(page, baseURL);
  await page.getByRole('link', { name: 'Create product', exact: true }).click();
  await page.getByLabel('Name', { exact: true }).fill(records.name);
  await page.getByLabel('Price ($)', { exact: true }).fill('1.25');
  await page.getByLabel('Stock', { exact: true }).fill('10');
  await page.getByRole('button', { name: 'Create product', exact: true }).click();
  await expect(page).toHaveURL(/\/product\?id=\d+$/);
  await records.waitForWrites();
  const productURL = page.url();
  const otherContext = await browser.newContext();
  try {
    const other = await otherContext.newPage();
    await login(other, baseURL);
    await other.goto(productURL);
    await expect(other.getByLabel('Stock', { exact: true })).toHaveValue('10');

    await page.getByLabel('Stock', { exact: true }).fill('20');
    await page.getByRole('button', { name: 'Update product', exact: true }).click();
    await expect(page.getByRole('status')).toContainText('Successfully updated product');
    await other.getByLabel('Stock', { exact: true }).fill('30');
    const [conflict] = await Promise.all([
      other.waitForResponse(response => response.request().method() === 'PUT'),
      other.getByRole('button', { name: 'Update product', exact: true }).click(),
    ]);
    expect(conflict.status()).toBe(409);
    expect((await conflict.json()).error.kind).toBe('edit_conflict');
    await expect(other.getByRole('alert')).toContainText(/reload/i);
    await expect(other.getByLabel('Stock', { exact: true })).toHaveValue('30');
    await expect(other.getByRole('button', { name: 'Update product', exact: true })).toBeDisabled();
    await page.reload();
    await expect(page.getByLabel('Stock', { exact: true })).toHaveValue('20');

    other.once('dialog', dialog => dialog.dismiss());
    await other.getByRole('button', { name: 'Reload latest', exact: true }).click();
    await expect(other.getByLabel('Stock', { exact: true })).toHaveValue('30');
    other.once('dialog', dialog => dialog.accept());
    await other.getByRole('button', { name: 'Reload latest', exact: true }).click();
    await expect(other.getByLabel('Stock', { exact: true })).toHaveValue('20');
    await expect(other.getByRole('button', { name: 'Update product', exact: true })).toBeEnabled();
    await other.getByLabel('Stock', { exact: true }).fill('30');
    await other.getByRole('button', { name: 'Update product', exact: true }).click();
    await expect(other.getByRole('status')).toContainText('Successfully updated product');
    await page.reload();
    await expect(page.getByLabel('Stock', { exact: true })).toHaveValue('30');
  } finally {
    await otherContext.close();
  }
});
