import { test as cleanupTest, expect } from './fixtures.js';

// Automatic setup precedes records; this audit runs after records teardown and
// keeps its independently observed IDs out of the cleanup implementation.
const test = cleanupTest.extend({
  audit: [async ({ request }, use) => {
    const login = await request.post('/api/users/login', { data: { name: 'admin', password: 'DemoAdmin1!' }, timeout: 5_000 });
    expect(login.status()).toBe(200);
    const { token } = await login.json();
    expect(typeof token).toBe('string');
    const options = { headers: { Authorization: `Bearer ${token}` }, timeout: 3_000 };
    const withinDeadline = deadline => {
      const remaining = deadline - Date.now();
      if (remaining <= 0) throw new Error('Audit phase deadline exceeded');
      return { ...options, timeout: Math.min(3_000, remaining) };
    };
    const audit = { created: [], options };
    try {
      await use(audit);
    } finally {
      try {
        const checkDeadline = Date.now() + 20_000;
        for (const entry of audit.created) {
          const response = await request.get(`/api/${entry.resource}?id=${entry.id}`, withinDeadline(checkDeadline));
          expect.soft(response.status(), `${entry.resource} ${entry.id}: ${entry.keep ? 'decoy must survive' : 'fixture must delete committed write'}`)
            .toBe(entry.keep ? 200 : 404);
        }
      } finally {
        // Keep red-before-fix runs clean too, but only after checking the fixture.
        const cleanupDeadline = Date.now() + 50_000;
        for (const resource of ['orders', 'products']) {
          for (const entry of audit.created.filter(entry => entry.resource === resource)) {
            try {
              if (!Number.isSafeInteger(entry.id) || entry.id <= 0) {
                expect.soft(false, 'Audit refused an invalid record ID').toBe(true);
                continue;
              }
              const response = await request.get(`/api/${resource}?id=${entry.id}`, withinDeadline(cleanupDeadline));
              if (response.status() === 404) continue;
              expect.soft(response.status(), `Audit read ${resource} ${entry.id}`).toBe(200);
              if (response.status() !== 200) continue;
              const record = (await response.json()).data?.[0];
              const owned = record?.ID === entry.id && (resource === 'products'
                ? record.name === entry.name
                : record.ownerid === entry.ownerid && record.items?.length === 1 && record.items[0].productid === entry.productid);
              expect.soft(owned, `Audit refused an unrelated ${resource} record`).toBe(true);
              if (!owned) continue;
              expect.soft(Number.isSafeInteger(record.version) && record.version > 0, 'Audit requires a usable record version').toBe(true);
              if (!Number.isSafeInteger(record.version) || record.version <= 0) continue;
              const deleted = await request.delete(`/api/${resource}?id=${entry.id}&version=${record.version}`, withinDeadline(cleanupDeadline));
              expect.soft(deleted.status(), `Audit fallback deletion of ${resource} ${entry.id}`).toBe(200);
              expect.soft((await request.get(`/api/${resource}?id=${entry.id}`, withinDeadline(cleanupDeadline))).status()).toBe(404);
            } catch {
              expect.soft(false, `Audit could not confirm fallback cleanup of ${resource} ${entry.id}`).toBe(true);
            }
          }
        }
      }
    }
  }, { auto: true, timeout: 90_000 }],
});

async function login(page) {
  await page.goto('/');
  await page.getByLabel('Username', { exact: true }).fill('admin');
  await page.getByLabel('Password', { exact: true }).fill('DemoAdmin1!');
  await page.getByRole('button', { name: 'Log in', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Products', exact: true })).toBeVisible();
}

async function fillProduct(page, name) {
  await page.getByRole('link', { name: 'Create product', exact: true }).click();
  await page.getByLabel('Name', { exact: true }).fill(name);
  await page.getByLabel('Price ($)', { exact: true }).fill('1.25');
  await page.getByLabel('Stock', { exact: true }).fill('10');
}

async function decoyProduct(request, audit, name) {
  const response = await request.post('/api/products', {
    ...audit.options, data: { name, symbol: '🍎', price: 1.25, numInStock: 10 },
  });
  expect(response.status()).toBe(201);
  const record = (await response.json()).data[0];
  expect(record.name).toBe(name);
  audit.created.push({ resource: 'products', id: record.ID, name, keep: true });
  return record;
}

test('recovers a committed product when its POST response is lost', async ({ page, request, records, audit }) => {
  await login(page);
  await decoyProduct(request, audit, `${records.name}-keep`);
  let lostID;
  await page.route('**/api/products', async route => {
    if (route.request().method() !== 'POST') return route.continue();
    try {
      const response = await route.fetch();
      expect(response.status()).toBe(201);
      const record = (await response.json()).data[0];
      expect(record.name).toBe(records.name);
      lostID = record.ID;
      audit.created.push({ resource: 'products', id: lostID, name: records.name, keep: false });
    } finally {
      await route.abort('failed');
    }
  });
  await fillProduct(page, records.name);
  await page.getByRole('button', { name: 'Create product', exact: true }).click();
  await expect(page.getByRole('alert')).toBeVisible();
  await records.waitForWrites();
  expect(Number.isSafeInteger(lostID) && lostID > 0).toBe(true);
  expect(records.products.has(lostID)).toBe(false);
});

test('recovers a committed order when its POST response is lost', async ({ page, request, records, audit }) => {
  await login(page);
  await fillProduct(page, records.name);
  const [productResponse] = await Promise.all([
    page.waitForResponse(response => new URL(response.url()).pathname === '/api/products' && response.request().method() === 'POST'),
    page.getByRole('button', { name: 'Create product', exact: true }).click(),
  ]);
  expect(productResponse.status()).toBe(201);
  const product = (await productResponse.json()).data[0];
  expect(product.name).toBe(records.name);
  audit.created.push({ resource: 'products', id: product.ID, name: records.name, keep: false });
  await records.waitForWrites();
  expect(records.products.has(product.ID)).toBe(true);
  await expect(page).toHaveURL(new RegExp(`/product\\?id=${product.ID}$`));
  await page.getByRole('link', { name: 'Orders', exact: true }).click();
  await page.getByRole('link', { name: 'Create order', exact: true }).click();
  const account = page.getByRole('combobox', { name: 'Account', exact: true });
  await expect(account).toHaveValue(/^[1-9]\d*$/);
  const ownerid = Number(await account.inputValue());
  expect(Number.isSafeInteger(ownerid) && ownerid > 0).toBe(true);
  const decoy = await decoyProduct(request, audit, `${records.name}-keep`);
  const decoyResponse = await request.post('/api/orders', {
    ...audit.options,
    data: { ownerid, items: [{ productid: decoy.ID, quantity: 2 }], paymentinfo: { cash: true } },
  });
  expect(decoyResponse.status()).toBe(201);
  const decoyOrder = (await decoyResponse.json()).data[0];
  expect(decoyOrder.ownerid).toBe(ownerid);
  expect(decoyOrder.items).toHaveLength(1);
  expect(decoyOrder.items[0].productid).toBe(decoy.ID);
  audit.created.push({ resource: 'orders', id: decoyOrder.ID, ownerid, productid: decoy.ID, keep: true });

  let lostID;
  await page.route('**/api/orders', async route => {
    if (route.request().method() !== 'POST') return route.continue();
    try {
      const response = await route.fetch();
      expect(response.status()).toBe(201);
      const record = (await response.json()).data[0];
      expect(record.ownerid).toBe(ownerid);
      expect(record.items).toHaveLength(1);
      expect(record.items[0].productid).toBe(product.ID);
      lostID = record.ID;
      audit.created.push({ resource: 'orders', id: lostID, ownerid, productid: product.ID, keep: false });
    } finally {
      await route.abort('failed');
    }
  });
  await page.getByRole('combobox', { name: 'Product', exact: true }).selectOption(String(product.ID));
  await page.getByLabel('Quantity to add', { exact: true }).fill('2');
  await page.getByRole('button', { name: 'Add item', exact: true }).click();
  await page.getByRole('button', { name: 'Create order', exact: true }).click();
  await expect(page.getByRole('alert')).toBeVisible();
  await records.waitForWrites();
  expect(Number.isSafeInteger(lostID) && lostID > 0).toBe(true);
  expect(records.orders.has(lostID)).toBe(false);
});
