import { test, expect } from './fixtures.js';

const originalPassword = 'BrowserSession1!';
const replacementPassword = 'BrowserSession2!';
const isResponse = (resource, method) => response => new URL(response.url()).pathname === `/api/${resource}`
  && response.request().method() === method;

async function signIn(page, name, password, expectedStatus = 200) {
  await page.getByLabel('Username', { exact: true }).fill(name);
  await page.getByLabel('Password', { exact: true }).fill(password);
  const [response] = await Promise.all([
    page.waitForResponse(isResponse('users/login', 'POST')),
    page.getByRole('button', { name: 'Log in', exact: true }).click(),
  ]);
  expect(response.status()).toBe(expectedStatus);
  if (expectedStatus === 200) {
    await expect(page.getByRole('heading', { name: 'Products', exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Refresh list', exact: true })).toBeEnabled();
  } else {
    await expect(page.getByRole('heading', { name: 'Log in', exact: true })).toBeVisible();
    await expect(page.getByRole('alert')).toContainText('Invalid user credentials');
  }
}

async function saveAccount(page, method) {
  const [response] = await Promise.all([
    page.waitForResponse(isResponse('users', method)),
    page.getByRole('button', { name: method === 'POST' ? 'Create user' : 'Update user', exact: true }).click(),
  ]);
  expect(response.status()).toBe(method === 'POST' ? 201 : 200);
  const user = (await response.json()).data[0];
  await expect(page.getByRole('status').filter({ hasText: `Successfully ${method === 'POST' ? 'created' : 'updated'} user ${user.ID}.` })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Update user', exact: true })).toBeEnabled();
  return user;
}

async function createAccount(page, records, baseURL) {
  await page.goto(baseURL);
  await signIn(page, 'admin', 'DemoAdmin1!');
  await page.getByRole('link', { name: 'Users', exact: true }).click();
  await page.getByRole('link', { name: 'Create user', exact: true }).click();
  await page.getByLabel('Username', { exact: true }).fill(records.name);
  await page.getByLabel('Password', { exact: true }).fill(originalPassword);
  await page.getByLabel('Confirm password', { exact: true }).fill(originalPassword);
  const account = await saveAccount(page, 'POST');
  await records.waitForWrites();
  expect(records.users.has(account.ID)).toBe(true);
  await expect(page.getByLabel('Password', { exact: true })).toHaveValue('');
  return account;
}

async function refreshProducts(page, expectedStatus) {
  const [response] = await Promise.all([
    page.waitForResponse(isResponse('products', 'GET')),
    page.getByRole('button', { name: 'Refresh list', exact: true }).click(),
  ]);
  expect(response.status()).toBe(expectedStatus);
  if (expectedStatus === 401) {
    await expect(page.getByRole('heading', { name: 'Log in', exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Log out', exact: true })).toHaveCount(0);
  } else {
    await expect(page.getByRole('heading', { name: 'Products', exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Refresh list', exact: true })).toBeEnabled();
  }
}

test('password reset invalidates an existing browser session while a blank-password save preserves it', async ({ page, browser, baseURL, records }) => {
  const account = await createAccount(page, records, baseURL);
  const otherContext = await browser.newContext();
  try {
    const customer = await otherContext.newPage();
    await customer.goto(baseURL);
    await signIn(customer, records.name, originalPassword);

    // The editor submits the unchanged role and omits its blank password fields.
    // This ordinary save must not make another session sign in again.
    const unchanged = await saveAccount(page, 'PUT');
    expect(unchanged.version).toBe(account.version + 1);
    await refreshProducts(customer, 200);

    await page.getByLabel('Password', { exact: true }).fill(replacementPassword);
    await page.getByLabel('Confirm password', { exact: true }).fill(replacementPassword);
    const reset = await saveAccount(page, 'PUT');
    expect(reset.version).toBe(unchanged.version + 1);
    await refreshProducts(customer, 401);

    await signIn(customer, records.name, originalPassword, 401);
    await signIn(customer, records.name, replacementPassword);
    await refreshProducts(customer, 200);
    await expect(customer.getByRole('link', { name: 'Users', exact: true })).toHaveCount(0);
  } finally {
    await otherContext.close();
  }
});

test('changing a role away and back never revives an old browser session', async ({ page, browser, baseURL, records }) => {
  const account = await createAccount(page, records, baseURL);
  const otherContext = await browser.newContext();
  try {
    const customer = await otherContext.newPage();
    await customer.goto(baseURL);
    await signIn(customer, records.name, originalPassword);

    await page.getByLabel('Role', { exact: true }).selectOption('employee');
    const promoted = await saveAccount(page, 'PUT');
    expect(promoted.version).toBe(account.version + 1);
    await page.getByLabel('Role', { exact: true }).selectOption('customer');
    const restored = await saveAccount(page, 'PUT');
    expect(restored.version).toBe(promoted.version + 1);

    // Make the first protected request only after the role matches again. A
    // comparison of token role alone would incorrectly accept this session.
    await refreshProducts(customer, 401);
    await signIn(customer, records.name, originalPassword);
    await refreshProducts(customer, 200);
    await expect(customer.getByRole('link', { name: 'Users', exact: true })).toHaveCount(0);
    await customer.getByRole('link', { name: 'Orders', exact: true }).click();
    await expect(customer.getByRole('heading', { name: 'Orders', exact: true })).toBeVisible();
    await expect(customer.getByText('No orders found.', { exact: true })).toBeVisible();
    await expect(customer.getByRole('combobox', { name: 'Account', exact: true })).toHaveCount(0);
  } finally {
    await otherContext.close();
  }
});
