import { test, expect } from './fixtures.js';

const passwords = {
  admin: 'DemoAdmin1!',
  employee: 'DemoEmployee1!',
  customer: 'DemoCustomer1!',
};

async function login(page, name = 'admin') {
  await page.goto('/');
  await page.getByLabel('Username', { exact: true }).fill(name);
  await page.getByLabel('Password', { exact: true }).fill(passwords[name]);
  await page.getByRole('button', { name: 'Log in', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Products', exact: true })).toBeVisible();
}

async function submit(page, resource, method, buttonName) {
  const [response] = await Promise.all([
    page.waitForResponse(response => new URL(response.url()).pathname === `/api/${resource}` && response.request().method() === method),
    page.getByRole('button', { name: buttonName, exact: true }).click(),
  ]);
  expect(response.status()).toBe(method === 'POST' ? 201 : 200);
  return (await response.json()).data?.[0];
}

async function openOrder(page) {
  await page.getByRole('link', { name: 'Orders', exact: true }).click();
  await page.getByRole('link', { name: 'Create order', exact: true }).click();
  await expect(page.getByRole('combobox', { name: 'Product', exact: true })).toBeEnabled();
}

async function addFirstProduct(page) {
  await page.getByRole('combobox', { name: 'Product', exact: true }).selectOption({ index: 1 });
  await page.getByLabel('Quantity to add', { exact: true }).fill('2');
  await page.getByRole('button', { name: 'Add item', exact: true }).click();
  await expect(page.getByRole('table', { name: 'Products in this order' }).getByRole('row')).toHaveCount(2);
}

async function confirmAction(page, action, accept) {
  await Promise.all([
    page.waitForEvent('dialog').then(async dialog => {
      expect(dialog.type()).toBe('confirm');
      expect(dialog.message()).toMatch(/unsaved|discard/i);
      if (accept) await dialog.accept();
      else await dialog.dismiss();
    }),
    action(),
  ]);
}

test('employee selects an account by name and persists the owner without gaining user management', async ({ page, records }) => {
  await login(page);
  await page.getByRole('link', { name: 'Create product', exact: true }).click();
  await page.getByLabel('Name', { exact: true }).fill(records.name);
  await page.getByLabel('Price ($)', { exact: true }).fill('1.25');
  await page.getByLabel('Stock', { exact: true }).fill('10');
  const product = await submit(page, 'products', 'POST', 'Create product');
  await records.waitForWrites();
  expect(records.products.has(product.ID)).toBe(true);
  await expect(page.getByRole('status').filter({ hasText: 'Successfully created product' })).toBeVisible();
  await page.getByRole('button', { name: 'Log out', exact: true }).click();
  await login(page, 'employee');
  await expect(page.getByRole('link', { name: 'Users', exact: true })).toHaveCount(0);
  await openOrder(page);

  const account = page.getByRole('combobox', { name: 'Account', exact: true });
  await expect(account).toBeEnabled();
  await page.getByRole('searchbox', { name: 'Search accounts', exact: true }).fill('customer');
  await page.getByRole('button', { name: 'Find accounts', exact: true }).click();
  await account.selectOption({ label: 'customer' });
  const ownerid = Number(await account.inputValue());
  expect(Number.isSafeInteger(ownerid) && ownerid > 0).toBe(true);
  await page.getByRole('combobox', { name: 'Product', exact: true }).selectOption(String(product.ID));
  await page.getByLabel('Quantity to add', { exact: true }).fill('2');
  await page.getByRole('button', { name: 'Add item', exact: true }).click();

  const unexpectedDialogs = [];
  const dismissUnexpected = dialog => { unexpectedDialogs.push(dialog.type()); return dialog.dismiss(); };
  page.on('dialog', dismissUnexpected);
  try {
    const order = await submit(page, 'orders', 'POST', 'Create order');
    await records.waitForWrites();
    expect(order.ownerid).toBe(ownerid);
    expect(records.orders.has(order.ID)).toBe(true);
    await expect(page).toHaveURL(new RegExp(`/order\\?id=${order.ID}$`));
    await expect(page.getByRole('status').filter({ hasText: `Successfully created order ${order.ID}.` })).toBeVisible();
    await page.reload();
    await expect(account).toHaveValue(String(ownerid));
    await expect(account.locator('option:checked')).toHaveText('customer');
    await expect(page.getByLabel(`Quantity for ${records.name}`, { exact: true })).toHaveValue('2');

    await page.getByLabel(`Quantity for ${records.name}`, { exact: true }).fill('3');
    await submit(page, 'orders', 'PUT', 'Update order');
    await expect(page.getByRole('status').filter({ hasText: `Successfully updated order ${order.ID}.` })).toBeVisible();
    await page.getByRole('link', { name: /Back to orders/ }).click();
    await expect(page.getByRole('heading', { name: 'Orders', exact: true })).toBeVisible();
    expect(unexpectedDialogs).toEqual([]);
  } finally {
    page.off('dialog', dismissUnexpected);
  }
});

test('customer order editor identifies the account by name and allows only that account', async ({ page }) => {
  await login(page, 'customer');
  await openOrder(page);
  const account = page.getByRole('combobox', { name: 'Account', exact: true });
  await expect(account).toBeDisabled();
  await expect(account.locator('option:checked')).toHaveText('customer');
  expect(await account.locator('option').evaluateAll(options => options.filter(option => option.value).map(option => option.textContent)))
    .toEqual(['customer']);
  await expect(page.getByRole('searchbox', { name: 'Search accounts', exact: true })).toHaveCount(0);
  await expect(page.getByLabel('Owner ID', { exact: true })).toHaveCount(0);
  await expect(page.getByRole('link', { name: 'Users', exact: true })).toHaveCount(0);
});

test('unsaved order drafts survive canceled navigation, reset, reload, and logout', async ({ page }) => {
  await login(page);
  await openOrder(page);
  await addFirstProduct(page);
  const quantity = page.getByRole('table', { name: 'Products in this order' }).getByRole('spinbutton');
  await expect(quantity).toHaveValue('2');

  await confirmAction(page, () => page.getByRole('link', { name: /Back to orders/ }).click(), false);
  await expect(page).toHaveURL(/\/order$/);
  await expect(quantity).toHaveValue('2');
  await confirmAction(page, () => page.evaluate(() => history.back()), false);
  await expect(page).toHaveURL(/\/order$/);
  await expect(quantity).toHaveValue('2');
  await confirmAction(page, () => page.getByRole('button', { name: 'Reset changes', exact: true }).click(), false);
  await expect(quantity).toHaveValue('2');

  const reloadDialog = page.waitForEvent('dialog');
  // Canceling a native reload can reject the navigation with ERR_ABORTED.
  const reload = page.reload().catch(error => error);
  const dialog = await reloadDialog;
  expect(dialog.type()).toBe('beforeunload');
  await dialog.dismiss();
  await reload;
  await expect(quantity).toHaveValue('2');
  await confirmAction(page, () => page.getByRole('button', { name: 'Log out', exact: true }).click(), false);
  await expect(quantity).toHaveValue('2');

  await confirmAction(page, () => page.getByRole('button', { name: 'Reset changes', exact: true }).click(), true);
  await expect(page.getByText('No items yet. Choose a product below.', { exact: true })).toBeVisible();
  // Reset restores the clean baseline, so returning to the list needs no prompt.
  await page.getByRole('link', { name: /Back to orders/ }).click();
  await expect(page.getByRole('heading', { name: 'Orders', exact: true })).toBeVisible();
  await page.getByRole('link', { name: 'Create order', exact: true }).click();
  const product = page.getByRole('combobox', { name: 'Product', exact: true });
  await expect(product).toBeEnabled();
  await product.selectOption({ index: 1 });
  await page.getByLabel('Quantity to add', { exact: true }).fill('3');
  await confirmAction(page, () => page.getByRole('button', { name: 'Reset changes', exact: true }).click(), false);
  await expect(product).not.toHaveValue('');
  await expect(page.getByLabel('Quantity to add', { exact: true })).toHaveValue('3');
  // A selected item is still an unsaved draft before Add item is clicked.
  await confirmAction(page, () => page.getByRole('link', { name: 'Products', exact: true }).click(), false);
  await expect(product).not.toHaveValue('');
  await confirmAction(page, () => page.evaluate(() => history.back()), true);
  await expect(page.getByRole('heading', { name: 'Orders', exact: true })).toBeVisible();
});

test('pending items require confirmation before saving and failed saves keep the draft protected', async ({ page }) => {
  await login(page);
  await openOrder(page);
  await addFirstProduct(page);
  const pendingProduct = page.getByRole('combobox', { name: 'Product', exact: true });
  await pendingProduct.selectOption({ index: 1 });
  await page.getByLabel('Quantity to add', { exact: true }).fill('3');
  let saveAttempts = 0;
  // Fail before sending a write so this error-path check cannot create an order.
  await page.route('**/api/orders', route => {
    if (route.request().method() !== 'POST') return route.continue();
    saveAttempts++;
    return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: { message: 'Injected order save failure' } }) });
  });
  await confirmAction(page, () => page.getByRole('button', { name: 'Create order', exact: true }).click(), false);
  expect(saveAttempts).toBe(0);
  await expect(pendingProduct).not.toHaveValue('');
  await expect(page.getByLabel('Quantity to add', { exact: true })).toHaveValue('3');
  await confirmAction(page, () => page.getByRole('button', { name: 'Create order', exact: true }).click(), true);
  await expect(page.getByRole('alert')).toHaveText('Injected order save failure');
  expect(saveAttempts).toBe(1);
  await expect(pendingProduct).not.toHaveValue('');
  await expect(page.getByLabel('Quantity to add', { exact: true })).toHaveValue('3');
  await confirmAction(page, () => page.getByRole('link', { name: /Back to orders/ }).click(), false);
  await expect(page.getByRole('table', { name: 'Products in this order' }).getByRole('spinbutton')).toHaveValue('2');
  await confirmAction(page, () => page.getByRole('button', { name: 'Log out', exact: true }).click(), true);
  await expect(page.getByRole('heading', { name: 'Log in', exact: true })).toBeVisible();
});
