import { test, expect } from './fixtures.js';

async function login(page, baseURL) {
  await page.goto(baseURL);
  await page.getByLabel('Username', { exact: true }).fill('admin');
  await page.getByLabel('Password', { exact: true }).fill('DemoAdmin1!');
  await page.getByRole('button', { name: 'Log in', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Products', exact: true })).toBeVisible();
}

const isWrite = (resource, method) => response => new URL(response.url()).pathname === `/api/${resource}`
  && response.request().method() === method;

async function submit(page, resource, method, button) {
  const [response] = await Promise.all([
    page.waitForResponse(isWrite(resource, method)),
    page.getByRole('button', { name: button, exact: true }).click(),
  ]);
  expect(response.status()).toBe(method === 'POST' ? 201 : 200);
  return (await response.json()).data?.[0];
}

async function createRecord(page, records, singular) {
  if (singular === 'user') {
    await page.getByRole('link', { name: 'Users', exact: true }).click();
    await page.getByRole('link', { name: 'Create user', exact: true }).click();
    await page.getByLabel('Username', { exact: true }).fill(records.name);
    await page.getByLabel('Password', { exact: true }).fill('BrowserUser1!');
    await page.getByLabel('Confirm password', { exact: true }).fill('BrowserUser1!');
    const user = await submit(page, 'users', 'POST', 'Create user');
    await records.waitForWrites();
    expect(records.users.has(user.ID)).toBe(true);
    return user;
  }

  await page.getByRole('link', { name: 'Create product', exact: true }).click();
  await page.getByLabel('Name', { exact: true }).fill(records.name);
  await page.getByLabel('Price ($)', { exact: true }).fill('1.25');
  await page.getByLabel('Stock', { exact: true }).fill('10');
  const product = await submit(page, 'products', 'POST', 'Create product');
  await records.waitForWrites();
  expect(records.products.has(product.ID)).toBe(true);
  if (singular === 'product') return product;

  await expect(page).toHaveURL(new RegExp(`/product\\?id=${product.ID}$`));
  await page.getByRole('link', { name: 'Orders', exact: true }).click();
  await page.getByRole('link', { name: 'Create order', exact: true }).click();
  await page.getByRole('combobox', { name: 'Product', exact: true }).selectOption(String(product.ID));
  await page.getByLabel('Quantity to add', { exact: true }).fill('2');
  await page.getByRole('button', { name: 'Add item', exact: true }).click();
  const order = await submit(page, 'orders', 'POST', 'Create order');
  await records.waitForWrites();
  expect(records.orders.has(order.ID)).toBe(true);
  return order;
}

for (const scenario of [
  { singular: 'product', label: () => 'Stock', initial: '10', saved: '20', draft: '30' },
  { singular: 'order', label: name => `Quantity for ${name}`, initial: '2', saved: '3', draft: '4' },
  { singular: 'user', label: () => 'Role', initial: 'customer', saved: 'employee', draft: 'admin' },
]) {
  const { singular, initial, saved, draft } = scenario;
  const resource = `${singular}s`;
  test(`a stale ${singular} delete preserves the newer record and draft until the user reloads`, async ({ page, browser, request, baseURL, records }) => {
    await login(page, baseURL);
    const created = await createRecord(page, records, singular);
    await expect(page).toHaveURL(new RegExp(`/${singular}\\?id=${created.ID}$`));
    const recordURL = page.url();
    const field = target => target.getByLabel(scenario.label(records.name), { exact: true });
    const change = (target, value) => singular === 'user' ? field(target).selectOption(value) : field(target).fill(value);
    await expect(field(page)).toHaveValue(initial);
    const otherContext = await browser.newContext();
    try {
      const other = await otherContext.newPage();
      await login(other, baseURL);
      await other.goto(recordURL);
      await expect(field(other)).toHaveValue(initial);

      await change(page, saved);
      const winner = await submit(page, resource, 'PUT', `Update ${singular}`);
      expect(winner.version).toBe(created.version + 1);
      await change(other, draft);

      const sentDeletes = [];
      other.on('request', request => {
        if (request.method() === 'DELETE' && new URL(request.url()).pathname === `/api/${resource}`) sentDeletes.push(request);
      });
      other.once('dialog', dialog => dialog.dismiss());
      await other.getByRole('button', { name: `Delete ${singular}`, exact: true }).click();
      await expect(field(other)).toHaveValue(draft);
      expect(sentDeletes).toHaveLength(0);

      other.once('dialog', dialog => dialog.accept());
      const [conflict] = await Promise.all([
        other.waitForResponse(isWrite(resource, 'DELETE')),
        other.getByRole('button', { name: `Delete ${singular}`, exact: true }).click(),
      ]);
      expect(conflict.status()).toBe(409);
      expect((await conflict.json()).error.kind).toBe('edit_conflict');
      const staleQuery = new URL(conflict.url()).searchParams;
      expect(staleQuery.get('id')).toBe(String(created.ID));
      expect(staleQuery.get('version')).toBe(String(created.version));
      await expect(other).toHaveURL(recordURL);
      await expect(other.getByRole('alert')).toContainText(/reload/i);
      await expect(field(other)).toHaveValue(draft);
      await expect(other.getByRole('button', { name: `Update ${singular}`, exact: true })).toBeDisabled();
      await expect(other.getByRole('button', { name: `Delete ${singular}`, exact: true })).toBeDisabled();

      // Independently verify the whole saved record, including order item IDs
      // and totals, before the UI is allowed to recover or delete anything.
      const options = { headers: { Authorization: conflict.request().headers().authorization }, timeout: 5_000 };
      const existing = await request.get(`/api/${resource}?id=${created.ID}`, options);
      expect(existing.status()).toBe(200);
      expect((await existing.json()).data[0]).toEqual(winner);

      other.once('dialog', dialog => dialog.dismiss());
      await other.getByRole('button', { name: 'Reload latest', exact: true }).click();
      await expect(field(other)).toHaveValue(draft);
      await expect(other.getByRole('button', { name: `Delete ${singular}`, exact: true })).toBeDisabled();
      other.once('dialog', dialog => dialog.accept());
      await other.getByRole('button', { name: 'Reload latest', exact: true }).click();
      await expect(field(other)).toHaveValue(saved);
      await expect(other.getByRole('button', { name: `Delete ${singular}`, exact: true })).toBeEnabled();

      other.once('dialog', dialog => dialog.accept());
      const [deleted] = await Promise.all([
        other.waitForResponse(isWrite(resource, 'DELETE')),
        other.getByRole('button', { name: `Delete ${singular}`, exact: true }).click(),
      ]);
      expect(deleted.status()).toBe(200);
      expect(new URL(deleted.url()).searchParams.get('version')).toBe(String(winner.version));
      expect(sentDeletes).toHaveLength(2);
      await expect(other).toHaveURL(new RegExp(`/${resource}$`));
      expect((await request.get(`/api/${resource}?id=${created.ID}`, options)).status()).toBe(404);
    } finally {
      await otherContext.close();
    }
  });
}
