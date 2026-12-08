import { test, expect } from './fixtures.js';

const isOrderPost = response => new URL(response.url()).pathname === '/api/orders'
  && response.request().method() === 'POST';

async function prepareOrder(page, records) {
  await page.goto('/');
  await page.getByLabel('Username', { exact: true }).fill('admin');
  await page.getByLabel('Password', { exact: true }).fill('DemoAdmin1!');
  await page.getByRole('button', { name: 'Log in', exact: true }).click();
  await page.getByRole('link', { name: 'Create product', exact: true }).click();
  await page.getByLabel('Name', { exact: true }).fill(records.name);
  await page.getByLabel('Price ($)', { exact: true }).fill('1.25');
  await page.getByLabel('Stock', { exact: true }).fill('10');
  const [response] = await Promise.all([
    page.waitForResponse(response => new URL(response.url()).pathname === '/api/products' && response.request().method() === 'POST'),
    page.getByRole('button', { name: 'Create product', exact: true }).click(),
  ]);
  expect(response.status()).toBe(201);
  const product = (await response.json()).data[0];
  await records.waitForWrites();
  expect(records.products.has(product.ID)).toBe(true);
  await expect(page).toHaveURL(new RegExp(`/product\\?id=${product.ID}$`));
  await page.getByRole('link', { name: 'Orders', exact: true }).click();
  await page.getByRole('link', { name: 'Create order', exact: true }).click();
  const account = page.getByRole('combobox', { name: 'Account', exact: true });
  await expect(account).toHaveValue(/^[1-9]\d*$/);
  const ownerid = Number(await account.inputValue());
  await page.getByRole('combobox', { name: 'Product', exact: true }).selectOption(String(product.ID));
  await page.getByLabel('Quantity to add', { exact: true }).fill('2');
  await page.getByRole('button', { name: 'Add item', exact: true }).click();
  return { product, ownerid };
}

function submission(request) {
  return { key: request.headers()['idempotency-key'], body: request.postDataJSON() };
}

// Read every owner page: a duplicate must not hide beyond the first page. The
// unique product identifies this run without relying on cleanup's ID tracking.
async function matchingOrders(request, authorization, ownerid, productid) {
  expect(typeof authorization === 'string' && authorization.startsWith('Bearer ')).toBe(true);
  const deadline = Date.now() + 10_000;
  const matches = [];
  let afterID = 0;
  for (let page = 0; page < 100; page++) {
    const remaining = deadline - Date.now();
    if (remaining <= 0) throw new Error('Order uniqueness lookup exceeded its deadline');
    const params = new URLSearchParams({ owner_id: ownerid, after_id: afterID, limit: 100, sort: 'id', order: 'asc' });
    const response = await request.get(`/api/orders?${params}`, {
      headers: { Authorization: authorization }, timeout: Math.min(5_000, remaining),
    });
    expect(response.status()).toBe(200);
    const rows = (await response.json()).data;
    expect(Array.isArray(rows)).toBe(true);
    for (const order of rows) {
      expect(Number.isSafeInteger(order.ID) && order.ID > afterID).toBe(true);
      afterID = order.ID;
      if (order.ownerid === ownerid && order.items?.some(item => item.productid === productid)) matches.push(order);
    }
    if (rows.length < 100) return matches;
  }
  throw new Error('Order uniqueness lookup exceeded its page limit');
}

async function expectPendingDraft(page, records, ownerid) {
  await expect(page).toHaveURL(/\/order$/);
  await expect(page.getByRole('button', { name: 'Retry original order', exact: true })).toBeEnabled();
  await expect(page.getByRole('combobox', { name: 'Account', exact: true })).toHaveValue(String(ownerid));
  const quantity = page.getByLabel(`Quantity for ${records.name}`, { exact: true });
  await expect(quantity).toHaveValue('2');
  await expect(quantity).toBeDisabled();
  await expect(page.getByRole('combobox', { name: 'Product', exact: true })).toBeDisabled();
}

async function retryAndReload(page, records, ownerid) {
  const [response] = await Promise.all([
    page.waitForResponse(isOrderPost),
    page.getByRole('button', { name: 'Retry original order', exact: true }).click(),
  ]);
  expect(response.status()).toBe(201);
  const order = (await response.json()).data[0];
  await records.waitForWrites();
  expect(records.orders.has(order.ID)).toBe(true);
  await expect(page).toHaveURL(new RegExp(`/order\\?id=${order.ID}$`));
  await expect(page.getByRole('button', { name: 'Retry original order', exact: true })).toHaveCount(0);
  await page.reload();
  await expect(page.getByRole('combobox', { name: 'Account', exact: true })).toHaveValue(String(ownerid));
  await expect(page.getByLabel(`Quantity for ${records.name}`, { exact: true })).toHaveValue('2');
  return order;
}

test('retrying an order after its committed response is lost returns the original order exactly once', async ({ page, request, records }) => {
  const { product, ownerid } = await prepareOrder(page, records);
  const attempts = [];
  let authorization;
  let committed;
  await page.route('**/api/orders', async route => {
    if (route.request().method() !== 'POST') return route.continue();
    attempts.push(submission(route.request()));
    authorization = route.request().headers().authorization;
    if (attempts.length > 1) return route.continue();
    try {
      // The real API commits first; only the browser's response is lost.
      const response = await route.fetch();
      expect(response.status()).toBe(201);
      committed = (await response.json()).data[0];
    } finally {
      await route.abort('failed');
    }
  });

  await page.getByRole('button', { name: 'Create order', exact: true }).click();
  await expect(page.getByRole('alert')).toBeVisible();
  await expectPendingDraft(page, records, ownerid);
  expect(attempts).toHaveLength(1);
  expect(typeof attempts[0].key === 'string' && attempts[0].key.length > 0).toBe(true);
  expect(committed.ownerid).toBe(ownerid);
  expect(committed.items).toHaveLength(1);
  expect(committed.items[0].productid).toBe(product.ID);
  expect((await matchingOrders(request, authorization, ownerid, product.ID)).map(order => order.ID)).toEqual([committed.ID]);

  const replayed = await retryAndReload(page, records, ownerid);
  expect(attempts).toHaveLength(2);
  expect(attempts[1]).toEqual(attempts[0]);
  expect(replayed.ID).toBe(committed.ID);
  expect((await matchingOrders(request, authorization, ownerid, product.ID)).map(order => order.ID)).toEqual([committed.ID]);
  // Leave the order to the fixture so it can resolve the initial uncertain POST
  // independently before deleting the order and its unique product.
});

for (const status of [502, 503]) {
  test(`an HTML ${status} preserves an order draft and permits a successful manual retry`, async ({ page, request, records }) => {
    const { product, ownerid } = await prepareOrder(page, records);
    const attempts = [];
    let authorization;
    await page.route('**/api/orders', route => {
      if (route.request().method() !== 'POST') return route.continue();
      attempts.push(submission(route.request()));
      authorization = route.request().headers().authorization;
      if (attempts.length > 1) return route.continue();
      // Simulate nginx responding before the write reaches the API.
      return route.fulfill({ status, contentType: 'text/html', body: `<html><body><h1>${status} Bad Gateway</h1><hr>nginx</body></html>` });
    });

    await page.getByRole('button', { name: 'Create order', exact: true }).click();
    await expect(page.getByRole('alert')).toHaveText(`The service is temporarily unavailable (HTTP ${status}). Please try again.`);
    await expectPendingDraft(page, records, ownerid);
    expect(attempts).toHaveLength(1);
    expect(typeof attempts[0].key === 'string' && attempts[0].key.length > 0).toBe(true);
    expect(await matchingOrders(request, authorization, ownerid, product.ID)).toEqual([]);

    const order = await retryAndReload(page, records, ownerid);
    expect(attempts).toHaveLength(2);
    expect(attempts[1]).toEqual(attempts[0]);
    expect((await matchingOrders(request, authorization, ownerid, product.ID)).map(record => record.ID)).toEqual([order.ID]);
  });
}
