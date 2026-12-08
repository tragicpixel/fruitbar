import { writeFile } from 'node:fs/promises';
import { test, expect } from '../e2e/fixtures.js';

test('record the portfolio walkthrough', async ({ page, records }, testInfo) => {
  const started = performance.now();
  const scenes = [];
  let product;
  let order;
  records.name = `Demo apple ${records.name.slice(-12)}`;

  async function scene(title, description, duration, action) {
    const start = (performance.now() - started) / 1000;
    scenes.push({ start, title, description });
    await action();
    // Reading time for the video, not a substitute for readiness assertions.
    const remaining = duration - ((performance.now() - started) / 1000 - start);
    if (remaining > 0) await new Promise(resolve => setTimeout(resolve, remaining * 1000));
  }
  async function submit(resource, method, button) {
    const [response] = await Promise.all([
      page.waitForResponse(response => new URL(response.url()).pathname === `/api/${resource}` && response.request().method() === method),
      page.getByRole('button', { name: button, exact: true }).click(),
    ]);
    expect(response.status()).toBe(method === 'POST' ? 201 : 200);
    return (await response.json()).data?.[0];
  }
  async function findProduct() {
    await page.getByRole('link', { name: 'Products', exact: true }).click();
    await page.getByLabel('Search products', { exact: true }).fill(records.name);
    await page.getByRole('button', { name: 'Apply filters', exact: true }).click();
    await page.getByRole('link', { name: `View / edit product ${product.ID}`, exact: true }).click();
    await expect(page.getByLabel('Name', { exact: true })).toHaveValue(records.name);
  }

  await scene('FRUITBAR / A SIMPLE CRUD APP', 'React + Go + PostgreSQL, running locally in Docker.', 7, async () => {
    await page.goto('/');
    await page.getByLabel('Username', { exact: true }).fill('admin');
    await page.getByLabel('Password', { exact: true }).fill('DemoAdmin1!');
    await page.getByRole('button', { name: 'Log in', exact: true }).click();
    await expect(page.getByRole('heading', { name: 'Products', exact: true })).toBeVisible();
  });
  await scene('01 / CREATE A PRODUCT', 'Add a catalog item with a price and a manual stock count.', 10, async () => {
    await page.getByRole('link', { name: 'Create product', exact: true }).click();
    await page.getByLabel('Name', { exact: true }).pressSequentially(records.name, { delay: 30 });
    await page.getByLabel('Price ($)', { exact: true }).fill('1.25');
    await page.getByLabel('Stock', { exact: true }).fill('10');
    product = await submit('products', 'POST', 'Create product');
    await records.waitForWrites();
    expect(records.products.has(product.ID)).toBe(true);
    await expect(page.getByRole('status').filter({ hasText: `Successfully created product ${product.ID}.` })).toBeVisible();
  });
  await scene('02 / FIND IT AGAIN', 'Search and sorting run on the API; the selected filters stay in the URL.', 8, async () => {
    await page.getByRole('link', { name: 'Products', exact: true }).click();
    await page.getByLabel('Search products', { exact: true }).pressSequentially(records.name, { delay: 30 });
    await page.getByLabel('Sort by', { exact: true }).selectOption('name');
    await page.getByRole('button', { name: 'Apply filters', exact: true }).click();
    await expect(page.getByRole('table', { name: 'Products list' }).getByRole('row')).toHaveCount(2);
    await expect(page.getByRole('link', { name: `View / edit product ${product.ID}`, exact: true })).toBeVisible();
  });
  await scene('03 / SAVE AN EDIT', 'Set stock to zero, save, then reload to verify it persisted.', 9, async () => {
    await page.getByRole('link', { name: `View / edit product ${product.ID}`, exact: true }).click();
    await expect(page.getByLabel('Stock', { exact: true })).toHaveValue('10');
    await page.getByLabel('Stock', { exact: true }).fill('0');
    await submit('products', 'PUT', 'Update product');
    await expect(page.getByRole('status').filter({ hasText: `Successfully updated product ${product.ID}.` })).toBeVisible();
    await page.reload();
    await expect(page.getByLabel('Stock', { exact: true })).toHaveValue('0');
    await page.getByRole('button', { name: 'Update product', exact: true }).scrollIntoViewIfNeeded();
  });
  await scene('04 / CREATE AN ORDER', 'Two items at $1.25: the server saves a $2.63 total, including 5% demo tax.', 11, async () => {
    await page.getByRole('link', { name: 'Orders', exact: true }).click();
    await page.getByRole('link', { name: 'Create order', exact: true }).click();
    await page.getByRole('combobox', { name: 'Product', exact: true }).selectOption(String(product.ID));
    await page.getByLabel('Quantity to add', { exact: true }).fill('2');
    await page.getByRole('button', { name: 'Add item', exact: true }).click();
    order = await submit('orders', 'POST', 'Create order');
    await records.waitForWrites();
    expect(records.orders.has(order.ID)).toBe(true);
    expect(order.total).toBe(2.63);
    await expect(page.getByRole('complementary', { name: 'Order details' }).getByText('$2.63', { exact: true })).toBeVisible();
    await page.getByRole('button', { name: 'Update order', exact: true }).scrollIntoViewIfNeeded();
    await expect(page.getByRole('complementary', { name: 'Order details' }).getByText('$2.63', { exact: true })).toBeInViewport();
  });
  await scene('05 / UPDATE AND RELOAD', 'Change the quantity to three. The saved total becomes $3.94.', 10, async () => {
    await page.getByLabel(`Quantity for ${records.name}`, { exact: true }).fill('3');
    const updated = await submit('orders', 'PUT', 'Update order');
    expect(updated.total).toBe(3.94);
    await expect(page.getByRole('status').filter({ hasText: `Successfully updated order ${order.ID}.` })).toBeVisible();
    await page.reload();
    await expect(page.getByLabel(`Quantity for ${records.name}`, { exact: true })).toHaveValue('3');
    await expect(page.getByRole('complementary', { name: 'Order details' }).getByText('$3.94', { exact: true })).toBeVisible();
    await page.getByRole('button', { name: 'Update order', exact: true }).scrollIntoViewIfNeeded();
    await expect(page.getByRole('complementary', { name: 'Order details' }).getByText('$3.94', { exact: true })).toBeInViewport();
  });
  await scene('06 / COMPLETE THE CRUD FLOW', 'Delete the demo order first, then its product. Existing records stay in place.', 11, async () => {
    page.once('dialog', dialog => dialog.accept());
    await submit('orders', 'DELETE', 'Delete order');
    await expect(page.getByRole('heading', { name: 'Orders', exact: true })).toBeVisible();
    await findProduct();
    page.once('dialog', dialog => dialog.accept());
    await submit('products', 'DELETE', 'Delete product');
    await expect(page.getByRole('heading', { name: 'Products', exact: true })).toBeVisible();
    await page.getByLabel('Search products', { exact: true }).fill(records.name);
    await page.getByRole('button', { name: 'Apply filters', exact: true }).click();
    await expect(page.getByText('No products found.', { exact: true })).toBeVisible();
  });
  await scene('SMALL SCOPE, THOUGHTFUL DETAILS', 'See the written walkthrough for permissions, migrations, and conflicting edits.', 5, async () => {
    await page.getByRole('button', { name: 'Clear filters', exact: true }).click();
    await expect(page.getByRole('button', { name: 'Refresh list', exact: true })).toBeEnabled();
  });

  await writeFile(testInfo.outputPath('scenes.json'), JSON.stringify({
    scenes, end: (performance.now() - started) / 1000,
  }, null, 2));
});
