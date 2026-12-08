import { test, expect } from './fixtures.js';

async function submit(page, resource, method, buttonName) {
  const [response] = await Promise.all([
    page.waitForResponse(response => new URL(response.url()).pathname === `/api/${resource}` && response.request().method() === method),
    page.getByRole('button', { name: buttonName, exact: true }).click(),
  ]);
  expect(response.status()).toBe(method === 'POST' ? 201 : 200);
  return (await response.json()).data?.[0];
}

test('admin creates a product, persists an edited order, and deletes both records', async ({ page, records }, testInfo) => {
  let product;
  let order;

  await test.step('Log in through the browser', async () => {
    await page.goto('/');
    await page.getByLabel('Username', { exact: true }).fill('admin');
    await page.getByLabel('Password', { exact: true }).fill('DemoAdmin1!');
    await page.getByRole('button', { name: 'Log in', exact: true }).click();
    await expect(page.getByRole('heading', { name: 'Products', exact: true })).toBeVisible();
  });

  await test.step('Create a unique product and reload its saved values', async () => {
    await page.getByRole('link', { name: 'Create product', exact: true }).click();
    await page.getByLabel('Name', { exact: true }).fill(records.name);
    await page.getByLabel('Symbol (optional)', { exact: true }).fill('🍎');
    await page.getByLabel('Price ($)', { exact: true }).fill('1.25');
    await page.getByLabel('Stock', { exact: true }).fill('10');
    product = await submit(page, 'products', 'POST', 'Create product');
    await records.waitForWrites();
    expect(product.name).toBe(records.name);
    expect(records.products.has(product.ID)).toBe(true);
    await expect(page).toHaveURL(new RegExp(`/product\\?id=${product.ID}$`));
    await expect(page.getByRole('status').filter({ hasText: `Successfully created product ${product.ID}.` })).toBeVisible();
    await page.reload();
    await expect(page.getByLabel('Name', { exact: true })).toHaveValue(records.name);
    await expect(page.getByLabel('Price ($)', { exact: true })).toHaveValue('1.25');
    await expect(page.getByLabel('Stock', { exact: true })).toHaveValue('10');
  });

  await test.step('Create an order with a server-calculated total', async () => {
    await page.getByRole('link', { name: 'Orders', exact: true }).click();
    await page.getByRole('link', { name: 'Create order', exact: true }).click();
    await page.getByRole('combobox', { name: 'Product', exact: true }).selectOption(String(product.ID));
    await page.getByLabel('Quantity to add', { exact: true }).fill('2');
    await page.getByRole('button', { name: 'Add item', exact: true }).click();
    order = await submit(page, 'orders', 'POST', 'Create order');
    await records.waitForWrites();
    expect(records.orders.has(order.ID)).toBe(true);
    await expect(page).toHaveURL(new RegExp(`/order\\?id=${order.ID}$`));
    await expect(page.getByRole('button', { name: 'Update order', exact: true })).toBeEnabled();
    await expect(page.getByRole('complementary', { name: 'Order details' }).getByText('$2.63', { exact: true })).toBeVisible();
  });

  await test.step('Edit quantity and verify persistence after a full reload', async () => {
    await page.getByLabel(`Quantity for ${records.name}`, { exact: true }).fill('3');
    await submit(page, 'orders', 'PUT', 'Update order');
    await expect(page.getByRole('status').filter({ hasText: `Successfully updated order ${order.ID}.` })).toBeVisible();
    await page.reload();
    await expect(page.getByLabel(`Quantity for ${records.name}`, { exact: true })).toHaveValue('3');
    const details = page.getByRole('complementary', { name: 'Order details' });
    await expect(details.getByText('$3.75', { exact: true })).toBeVisible();
    await expect(details.getByText('$3.94', { exact: true })).toBeVisible();
    await expect(details.getByText('Includes $0.19 tax.', { exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Update order', exact: true })).toBeEnabled();
    const screenshot = testInfo.outputPath('persisted-order.png');
    await page.screenshot({ path: screenshot, fullPage: true });
    await testInfo.attach('Persisted edited order', { path: screenshot, contentType: 'image/png' });
  });

  await test.step('Delete only this run’s order and product through the UI', async () => {
    page.once('dialog', dialog => dialog.accept());
    await submit(page, 'orders', 'DELETE', 'Delete order');
    await expect(page.getByRole('heading', { name: 'Orders', exact: true })).toBeVisible();
    await page.getByRole('link', { name: 'Products', exact: true }).click();
    await page.getByLabel('Search products', { exact: true }).fill(records.name);
    await page.getByRole('button', { name: 'Apply filters', exact: true }).click();
    await page.getByRole('link', { name: `View / edit product ${product.ID}`, exact: true }).click();
    await expect(page.getByLabel('Name', { exact: true })).toHaveValue(records.name);
    page.once('dialog', dialog => dialog.accept());
    await submit(page, 'products', 'DELETE', 'Delete product');
    await expect(page.getByRole('heading', { name: 'Products', exact: true })).toBeVisible();
    await page.getByLabel('Search products', { exact: true }).fill(records.name);
    await page.getByRole('button', { name: 'Apply filters', exact: true }).click();
    await expect(page.getByText('No products found.', { exact: true })).toBeVisible();
  });

  await test.step('Log out and verify that the session stays cleared', async () => {
    await page.getByRole('button', { name: 'Log out', exact: true }).click();
    await expect(page.getByRole('heading', { name: 'Log in', exact: true })).toBeVisible();
    await page.reload();
    await expect(page.getByRole('heading', { name: 'Log in', exact: true })).toBeVisible();
  });
});
