import { test, expect } from './fixtures.js';
import { reloadSavedProduct } from '../demo/product-reload.js';

test('recording rejects a failed product reload even when default stock matches the saved zero', async ({ page, records }) => {
  await page.goto('/');
  await page.getByLabel('Username', { exact: true }).fill('admin');
  await page.getByLabel('Password', { exact: true }).fill('DemoAdmin1!');
  await page.getByRole('button', { name: 'Log in', exact: true }).click();
  await page.getByRole('link', { name: 'Create product', exact: true }).click();
  await page.getByLabel('Name', { exact: true }).fill(records.name);
  await page.getByLabel('Price ($)', { exact: true }).fill('1.25');
  await page.getByLabel('Stock', { exact: true }).fill('10');
  const [created] = await Promise.all([
    page.waitForResponse(response => new URL(response.url()).pathname === '/api/products' && response.request().method() === 'POST'),
    page.getByRole('button', { name: 'Create product', exact: true }).click(),
  ]);
  expect(created.status()).toBe(201);
  const product = (await created.json()).data[0];
  await records.waitForWrites();
  expect(records.products.has(product.ID)).toBe(true);
  await expect(page.getByRole('button', { name: 'Update product', exact: true })).toBeEnabled();
  await page.getByLabel('Stock', { exact: true }).fill('0');
  const [updated] = await Promise.all([
    page.waitForResponse(response => new URL(response.url()).pathname === '/api/products' && response.request().method() === 'PUT'),
    page.getByRole('button', { name: 'Update product', exact: true }).click(),
  ]);
  expect(updated.status()).toBe(200);
  await expect(page.getByRole('status').filter({ hasText: `Successfully updated product ${product.ID}.` })).toBeVisible();
  const expected = { ...product, numInStock: 0 };
  const failReload = route => {
    const request = route.request();
    if (request.method() !== 'GET' || new URL(request.url()).searchParams.get('id') !== String(product.ID)) return route.continue();
    return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: { message: 'Injected product reload failure' } }) });
  };
  await page.route('**/api/products?*', failReload);
  try {
    // Exercise the same helper as the recording; an unloaded form also contains 0.
    await expect(reloadSavedProduct(page, expected)).rejects.toThrow('Product reload failed (HTTP 500).');
    await expect(page.getByRole('alert')).toHaveText('Injected product reload failure');
    await expect(page.getByLabel('Name', { exact: true })).toHaveValue('');
    await expect(page.getByLabel('Stock', { exact: true })).toHaveValue('0');
    await expect(page.getByRole('button', { name: 'Update product', exact: true })).toBeDisabled();
  } finally {
    await page.unroute('**/api/products?*', failReload);
  }
  // A real successful reload must still accept an intentionally saved zero.
  await reloadSavedProduct(page, expected);
  await expect(page.getByLabel('Name', { exact: true })).toHaveValue(records.name);
  await expect(page.getByRole('button', { name: 'Update product', exact: true })).toBeEnabled();
});
