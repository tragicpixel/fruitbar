import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';

// Run against an already-started stack. Only records created by this run are edited/deleted.
const baseURL = new URL(process.env.FRUITBAR_SMOKE_BASE_URL || 'http://127.0.0.1:3000');
const runName = `smoke-${Date.now()}-${randomUUID().slice(0, 8)}`;
const password = `Smoke1!${randomUUID()}`;
const created = { orders: 0, products: 0, users: 0 };
let adminToken;
let requestCount = 0;
let stage = 'readiness';

function check(condition, message) {
  assert.ok(condition, message);
}

async function request(resource, { token, method = 'GET', data, expected = 200 } = {}) {
  let response;
  try {
    response = await fetch(new URL(`/api/${resource}`, baseURL), {
      method,
      headers: {
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
        ...(data !== undefined ? { 'Content-Type': 'application/json' } : {}),
      },
      ...(data !== undefined ? { body: JSON.stringify(data) } : {}),
      signal: AbortSignal.timeout(10000),
    });
  } catch {
    throw new Error(`${method} ${resource}: network failure or timeout`);
  }
  requestCount += 1;
  const statuses = Array.isArray(expected) ? expected : [expected];
  check(statuses.includes(response.status), `${method} ${resource}: unexpected HTTP ${response.status}`);
  check(response.headers.get('content-type')?.includes('application/json'), `${resource}: expected JSON response`);
  let body;
  try {
    body = await response.json();
  } catch {
    throw new Error(`${resource}: invalid JSON response`);
  }
  // Do not print response bodies: a broken endpoint could include credentials.
  return { ...body, status: response.status, range: response.headers.get('content-range') };
}

function single(response) {
  check(Array.isArray(response.data) && response.data.length === 1, 'Expected exactly one returned record');
  const record = response.data[0];
  check(Number.isSafeInteger(record.ID) && record.ID > 0, 'Expected a positive record ID');
  check(Number.isSafeInteger(record.version) && record.version > 0, 'Expected a positive record version');
  return record;
}

async function login(name, loginPassword) {
  const response = await request('users/login', { method: 'POST', data: { name, password: loginPassword } });
  check(typeof response.token === 'string' && response.token.length > 0, 'Login returned no token');
  return response.token;
}

async function read(resource, id, token = adminToken) {
  return single(await request(`${resource}?id=${id}`, { token }));
}

let failure;
const cleanupFailures = [];
try {
  for (const resource of ['users', 'products', 'orders']) {
    check((await request(`${resource}/health`)).ok === true, `${resource}: database is not ready`);
  }
  stage = 'seed logins and role checks';
  adminToken = await login('admin', 'DemoAdmin1!');
  const employeeToken = await login('employee', 'DemoEmployee1!');
  const seedCustomerToken = await login('customer', 'DemoCustomer1!');
  await request('products', { expected: 401 });
  await request('users', { token: employeeToken, expected: 403 });
  await request('users', { token: seedCustomerToken, expected: 403 });

  stage = 'disposable user CRUD';
  const user = single(await request('users', {
    token: adminToken, method: 'POST', expected: 201,
    data: { name: runName, password, role: 'customer' },
  }));
  check(user.name === runName, 'Created user does not match this run');
  created.users = user.ID;
  check(!Object.hasOwn(user, 'password'), 'User response exposed a password field');
  const renamedUser = `${runName}-edited`;
  await request('users', {
    token: adminToken, method: 'PUT',
    data: { id: user.ID, version: user.version, name: renamedUser, role: 'customer', password: '' },
  });
  const staleUser = await request('users', {
    token: adminToken, method: 'PUT', expected: 409,
    data: { ID: user.ID, version: user.version, name: `${runName}-stale`, role: 'employee', password: 'StalePassword1!' },
  });
  check(staleUser.error?.kind === 'edit_conflict', 'Stale user update was not rejected as an edit conflict');
  const staleUserDelete = await request(`users?id=${user.ID}&version=${user.version}`, {
    token: adminToken, method: 'DELETE', expected: 409,
  });
  check(staleUserDelete.error?.kind === 'edit_conflict', 'Stale user deletion was not rejected as an edit conflict');
  const persistedUser = await read('users', user.ID);
  check(persistedUser.name === renamedUser && persistedUser.role === 'customer' && persistedUser.version === user.version + 1 && !Object.hasOwn(persistedUser, 'password'), 'User update/read failed');
  const customerToken = await login(renamedUser, password); // Blank update must preserve the password.

  stage = 'disposable product CRUD and zero stock';
  const productInput = { name: runName, symbol: '🍎', price: 1.25, numInStock: 10 };
  const product = single(await request('products', {
    token: adminToken, method: 'POST', expected: 201, data: productInput,
  }));
  check(product.name === runName, 'Created product does not match this run');
  created.products = product.ID;
  await request('products', {
    token: employeeToken, method: 'PUT', expected: 403, data: { ...productInput, ID: product.ID, version: product.version },
  });
  let updatedProduct = single(await request('products', {
    token: adminToken, method: 'PUT', data: { ...productInput, ID: product.ID, version: product.version, numInStock: 0 },
  }));
  check((await read('products', product.ID, customerToken)).numInStock === 0, 'Zero stock was not persisted');
  updatedProduct = single(await request('products?fields=numInStock', {
    token: adminToken, method: 'PUT', data: { ID: product.ID, version: updatedProduct.version, numInStock: 10 },
  }));
  const staleProduct = await request('products?fields=numInStock', {
    token: adminToken, method: 'PUT', expected: 409, data: { ID: product.ID, version: product.version, numInStock: 999 },
  });
  check(staleProduct.error?.kind === 'edit_conflict', 'Stale partial product update was not rejected');
  const staleProductDelete = await request(`products?id=${product.ID}&version=${product.version}`, {
    token: adminToken, method: 'DELETE', expected: 409,
  });
  check(staleProductDelete.error?.kind === 'edit_conflict', 'Stale product deletion was not rejected as an edit conflict');
  check((await read('products', product.ID)).numInStock === 10, 'Stale product update overwrote the saved stock');

  stage = 'disposable order CRUD and ownership';
  const orderInput = {
    ownerid: user.ID, items: [{ productid: product.ID, quantity: 2 }], paymentinfo: { cash: true },
  };
  const order = single(await request('orders', {
    token: customerToken, method: 'POST', expected: 201, data: orderInput,
  }));
  check(order.ownerid === user.ID, 'Created order does not belong to this run');
  created.orders = order.ID;
  let stored = await read('orders', order.ID, customerToken);
  check(stored.subtotal === 2.5 && stored.tax === 0.13 && stored.total === 2.63, 'Created order totals were not persisted correctly');
  check(stored.items.length === 1 && stored.items[0].unitprice === 1.25, 'Order price snapshot is incorrect');
  await request(`orders?id=${order.ID}`, { token: seedCustomerToken, expected: 403 });
  await request('orders', {
    token: seedCustomerToken, method: 'PUT', expected: 403, data: { ...orderInput, ID: order.ID, version: order.version },
  });
  const ownList = await request('orders?limit=1000', { token: customerToken });
  check(ownList.data.length === 1 && ownList.data[0].ID === order.ID && ownList.range?.endsWith('/1'), 'Customer order list or count is incorrect');
  check(ownList.data[0].ownername === renamedUser, 'Customer order list did not include the current account name');

  stage = 'list search, filters, sorting, and offsets';
  const query = encodeURIComponent(runName);
  for (const sort of ['stock', 'name']) {
    const result = await request(`products?q=${query}&sort=${sort}&order=desc&limit=1`, { token: adminToken });
    check(single(result).ID === product.ID && result.range === `products=${product.ID}-${product.ID}/1`, 'Product search/sort returned the wrong record or count');
  }
  const offsetPage = await request(`products?q=${query}&offset=1&limit=1&sort=name`, { token: adminToken });
  check(Array.isArray(offsetPage.data) && offsetPage.data.length === 0 && offsetPage.range === 'products=0-0/1', 'Offset pagination changed the filtered count or returned an extra product');
  const userPage = await request(`users?q=${query}&role=customer&sort=name&limit=1`, { token: adminToken });
  check(single(userPage).ID === user.ID && userPage.range === `users=${user.ID}-${user.ID}/1`, 'User name/role filters returned the wrong record or count');
  const ownerPage = await request(`orders?owner_id=${user.ID}&sort=total&order=desc&limit=1`, { token: adminToken });
  check(single(ownerPage).ID === order.ID && ownerPage.range === `orders=${order.ID}-${order.ID}/1`, 'Order owner filter or total sort returned the wrong record or count');
  check(single(ownerPage).ownername === renamedUser, 'Filtered order list did not include the current account name');
  await request(`orders?owner_id=${user.ID}`, { token: seedCustomerToken, expected: 403 });
  await request('products?sort=unsupported', { token: adminToken, expected: 400 });
  await request(`products?sort=${encodeURIComponent('price DESC; SELECT 1')}`, { token: adminToken, expected: 400 });
  await request('products?offset=0&after_id=0', { token: adminToken, expected: 400 });

  stage = 'referenced-record deletion guards';
  for (const resource of ['orders', 'products', 'users']) {
    await request(`${resource}?id=${created[resource]}`, { token: adminToken, method: 'DELETE', expected: 400 });
  }
  const referencedProduct = await request(`products?id=${product.ID}&version=${updatedProduct.version}`, { token: adminToken, method: 'DELETE', expected: 409 });
  const referencedUser = await request(`users?id=${user.ID}&version=${persistedUser.version}`, { token: adminToken, method: 'DELETE', expected: 409 });
  check(referencedProduct.error?.kind !== 'edit_conflict' && referencedUser.error?.kind !== 'edit_conflict', 'Reference guards were mistaken for stale versions');

  stage = 'order updates and preserved prices';
  await request('products?fields=price', {
    token: adminToken, method: 'PUT', data: { ID: product.ID, version: updatedProduct.version, price: 2 },
  });
  check((await read('orders', order.ID, customerToken)).total === 2.63, 'Product price edit changed an existing order');
  const updatedOrder = single(await request('orders', {
    token: customerToken, method: 'PUT',
    data: { ...orderInput, ID: order.ID, version: order.version, items: [{ productid: product.ID, quantity: 3 }] },
  }));
  await request('orders?fields=paymentinfo', {
    token: employeeToken, method: 'PUT', data: { ID: order.ID, version: updatedOrder.version, paymentinfo: { cash: false } },
  });
  const staleOrder = await request('orders', {
    token: customerToken, method: 'PUT', expected: 409,
    data: { ...orderInput, ID: order.ID, version: order.version, items: [{ productid: product.ID, quantity: 999 }] },
  });
  check(staleOrder.error?.kind === 'edit_conflict', 'Stale order update was not rejected');
  const staleOrderDelete = await request(`orders?id=${order.ID}&version=${order.version}`, {
    token: customerToken, method: 'DELETE', expected: 409,
  });
  check(staleOrderDelete.error?.kind === 'edit_conflict', 'Stale order deletion was not rejected as an edit conflict');
  stored = await read('orders', order.ID, customerToken);
  check(stored.subtotal === 3.75 && stored.tax === 0.19 && stored.total === 3.94, 'Updated order totals are incorrect');
  check(stored.items.length === 1 && stored.items[0].quantity === 3 && stored.items[0].unitprice === 1.25, 'Order item update or price snapshot failed');
  check(stored.paymentinfo.cash === false, 'Mock payment update was not persisted');

  stage = 'password and role changes invalidate existing sessions';
  let account = single(await request('users?fields=role,password', {
    token: adminToken, method: 'PUT',
    data: { ID: user.ID, version: persistedUser.version, role: 'customer', password: '' },
  }));
  await read('orders', order.ID, customerToken); // Unchanged role and blank password keep the session.
  const replacementPassword = `Replacement1!${randomUUID()}`;
  account = single(await request('users?fields=password', {
    token: adminToken, method: 'PUT',
    data: { ID: user.ID, version: account.version, password: replacementPassword },
  }));
  check(!['password', 'auth_version', 'AuthVersion'].some(field => Object.hasOwn(account, field)), 'User response exposed credentials or internal session metadata');
  for (const resource of ['products', 'orders', `users/accounts?id=${user.ID}`]) {
    await request(resource, { token: customerToken, expected: 401 });
  }
  await request('users/login', { method: 'POST', data: { name: renamedUser, password }, expected: 401 });
  const resetToken = await login(renamedUser, replacementPassword);
  await read('orders', order.ID, resetToken);
  account = single(await request('users?fields=role', {
    token: adminToken, method: 'PUT', data: { ID: user.ID, version: account.version, role: 'employee' },
  }));
  await request('products', { token: resetToken, expected: 401 });
  const changedRoleToken = await login(renamedUser, replacementPassword);
  await request('orders', { token: changedRoleToken });
  await request('users?fields=role', {
    token: adminToken, method: 'PUT', data: { ID: user.ID, version: account.version, role: 'customer' },
  });
  await request('products', { token: resetToken, expected: 401 }); // Returning to the old role cannot revive it.
  await request('products', { token: changedRoleToken, expected: 401 });
  await read('orders', order.ID, await login(renamedUser, replacementPassword));
} catch (error) {
  failure = `${stage}: ${error.message}`;
} finally {
  // Dependency order matters. Never search for/delete other records, even on failure.
  for (const resource of ['orders', 'products', 'users']) {
    const id = created[resource];
    if (!id || !adminToken) continue;
    try {
      const existing = await request(`${resource}?id=${id}`, { token: adminToken, expected: [200, 404] });
      if (existing.status !== 404) {
        const record = single(existing);
        check(record.ID === id, 'Cleanup lookup returned a different record');
        await request(`${resource}?id=${id}&version=${record.version}`, { token: adminToken, method: 'DELETE', expected: [200, 404] });
      }
      await request(`${resource}?id=${id}`, { token: adminToken, expected: 404 });
      created[resource] = 0;
    } catch {
      cleanupFailures.push(`${resource} ID ${id}`);
    }
  }
}

if (failure || cleanupFailures.length) {
  if (failure) console.error(`Smoke test failed: ${failure}`);
  if (cleanupFailures.length) console.error(`Could not confirm cleanup of this run's records: ${cleanupFailures.join(', ')}`);
  process.exitCode = 1;
} else {
  console.log(`Smoke test passed: ${requestCount} HTTP checks; disposable records removed.`);
}
