import React from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import App, { createAppRouter } from './App';
const timestamp = '2026-12-08T10:00:00Z';
const product = { ID: 7, version: 1, name: 'Apple', symbol: '🍎', price: 1.25, numInStock: 100, CreatedAt: timestamp, UpdatedAt: timestamp };
const user = { ID: 23, version: 1, name: 'Customer Twenty Three', role: 'customer', CreatedAt: timestamp, UpdatedAt: timestamp };
const order = { ID: 8, version: 1, ownerid: 1, paymentinfo: { cash: false }, items: [{ productid: 7, quantity: 2, unitprice: 1.25 }], subtotal: 2.5, tax: 0.13, total: 2.63, CreatedAt: timestamp, UpdatedAt: timestamp };
const routers = [];
const accounts = [{ ID: 1, name: 'admin' }, { ID: 2, name: 'employee' }, { ID: user.ID, name: user.name }];
function response(body, status = 200, range) {
  return { ok: status < 400, status, headers: new Headers(range ? { 'Content-Range': range } : {}), json: async () => body };
}
function start(path, handler) {
  window.history.replaceState({}, '', path);
  vi.stubGlobal('fetch', vi.fn(async (url, options) => {
    const parsed = new URL(url, 'http://localhost');
    if (parsed.pathname === '/api/users/accounts') {
      const data = parsed.searchParams.has('id') ? accounts.filter(account => account.ID === Number(parsed.searchParams.get('id'))) : accounts;
      return response({ data }, 200, `accounts=0-0/${data.length}`);
    }
    return handler(parsed, options);
  }));
  const router = createAppRouter();
  routers.push(router);
  return render(<App router={router} />);
}
function requests(method) { return fetch.mock.calls.filter(([, options]) => options.method === method); }
beforeEach(() => {
  localStorage.clear();
  localStorage.setItem('token', JSON.stringify(`header.${btoa(JSON.stringify({ UserID: 1, UserRole: 'admin' }))}.signature`));
  vi.spyOn(window, 'confirm').mockReturnValue(true);
});
afterEach(() => { cleanup(); routers.splice(0).forEach(router => router.dispose()); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

it('displays a UTF-8 JWT username with accents, CJK, and emoji in the account header', async () => {
  const name = 'José 山田 👩🏽‍💻';
  const bytes = new TextEncoder().encode(JSON.stringify({ UserID: 1, UserRole: 'admin', UserName: name }));
  const payload = btoa(String.fromCharCode(...bytes)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  localStorage.setItem('token', JSON.stringify(`header.${payload}.signature`));
  start('/products', () => response({ data: [] }, 200, 'products=0-0/0'));
  await screen.findByText('No products found.');
  expect(within(screen.getByRole('banner')).getByText(name)).toBeInTheDocument();
});

it('logs out immediately and removes the persisted session', async () => {
  start('/products', () => response({ data: [] }, 200, 'products=0-0/0'));
  await screen.findByText('No products found.');
  fireEvent.click(screen.getByRole('button', { name: 'Log out' }));
  expect(screen.getByRole('heading', { name: 'Log in' })).toBeInTheDocument();
  expect(localStorage.getItem('token')).toBeNull();
});

it('handles malformed stored tokens and a rejected login without crashing', async () => {
  localStorage.setItem('token', 'broken json');
  start('/products', () => response({ error: { message: 'Invalid user credentials.' } }, 401));
  fireEvent.change(screen.getByLabelText('Username'), { target: { value: 'wrong' } });
  fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'wrong' } });
  fireEvent.click(screen.getByRole('button', { name: 'Log in' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('Invalid user credentials.');
  expect(screen.getByRole('button', { name: 'Log in' })).toBeEnabled();
});

it('loads the requested user, resets edits, and blocks mismatched passwords', async () => {
  start('/user?id=23', (url, options) => {
    expect(url.searchParams.get('id') || '23').toBe('23');
    return response({ data: [options.method === 'PUT' ? { ...user, ...JSON.parse(options.body) } : user] });
  });
  await screen.findByDisplayValue(user.name);
  fireEvent.change(screen.getByLabelText('Username'), { target: { value: 'Changed' } });
  fireEvent.change(screen.getByLabelText('Role'), { target: { value: 'employee' } });
  fireEvent.click(screen.getByRole('button', { name: 'Reset changes' }));
  expect(screen.getByLabelText('Username')).toHaveValue(user.name);
  expect(screen.getByLabelText('Role')).toHaveValue('customer');
  fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'Password1!' } });
  fireEvent.change(screen.getByLabelText('Confirm password'), { target: { value: 'Different1!' } });
  fireEvent.click(screen.getByRole('button', { name: 'Update user' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('Passwords must match.');
  expect(screen.getByLabelText('Confirm password')).toHaveFocus();
  expect(screen.getByLabelText('Confirm password')).toHaveAccessibleDescription('Passwords must match.');
  expect(screen.getByLabelText('Confirm password')).toHaveAttribute('aria-invalid', 'true');
  expect(requests('PUT')).toHaveLength(0);
  fireEvent.click(screen.getByRole('button', { name: 'Reset changes' }));
  fireEvent.click(screen.getByRole('button', { name: 'Update user' }));
  await waitFor(() => expect(requests('PUT')).toHaveLength(1));
  expect(JSON.parse(requests('PUT')[0][1].body)).toEqual({ ID: 23, version: 1, name: user.name, role: 'customer' });
  await screen.findByText('Successfully updated user 23.');
});

it('saves zero stock and removes a product without a stuck progress message', async () => {
  start('/product?id=7', (url, options) => {
    if (options.method === 'PUT') return response({ data: [{ ...product, ...JSON.parse(options.body), version: 2 }] });
    if (options.method === 'DELETE') return response({});
    return response({ data: url.searchParams.has('id') ? [product] : [] });
  });
  await screen.findByDisplayValue('Apple');
  fireEvent.change(screen.getByLabelText('Stock'), { target: { value: '0' } });
  fireEvent.click(screen.getByRole('button', { name: 'Update product' }));
  await screen.findByText('Successfully updated product 7.');
  expect(JSON.parse(requests('PUT')[0][1].body)).toMatchObject({ ID: 7, price: 1.25, numInStock: 0 });
  fireEvent.click(screen.getByRole('button', { name: 'Delete product' }));
  await screen.findByRole('heading', { name: 'Products' });
  expect(requests('DELETE')[0][0]).toBe('/api/products?id=7&version=2');
  await screen.findByText('No products found.');
  expect(screen.queryByText(/Please wait/)).not.toBeInTheDocument();
});

it('creates an order without an id, combines duplicate products, and sends the order contract', async () => {
  let saved = order;
  start('/order', (url, options) => {
    if (url.pathname === '/api/products') return response({ data: [product] });
    if (options.method === 'POST') { saved = { ...order, ...JSON.parse(options.body) }; return response({ data: [saved] }); }
    return response({ data: [saved] });
  });
  await screen.findByRole('option', { name: '🍎 Apple' });
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  fireEvent.change(screen.getByLabelText('Product'), { target: { value: '7' } });
  fireEvent.change(screen.getByLabelText('Quantity to add'), { target: { value: '2' } });
  fireEvent.click(screen.getByRole('button', { name: 'Add item' }));
  fireEvent.change(screen.getByLabelText('Product'), { target: { value: '7' } });
  fireEvent.click(screen.getByRole('button', { name: 'Add item' }));
  expect(screen.getByLabelText('Quantity for Apple')).toHaveValue(3);
  fireEvent.change(screen.getByLabelText('Quantity for Apple'), { target: { value: '4' } });
  fireEvent.click(screen.getByRole('button', { name: 'Create order' }));
  await screen.findByText('Successfully created order 8.');
  expect(JSON.parse(requests('POST')[0][1].body)).toEqual({ ownerid: 1, items: [{ productid: 7, quantity: 4 }], paymentinfo: { cash: true } });
  await waitFor(() => expect(screen.getByRole('button', { name: 'Update order' })).toBeEnabled());
});

it('freezes an uncertain order and recovers current saved details with the original request key and payload', async () => {
  const banana = { ...product, ID: 9, name: 'Banana', symbol: '🍌' };
  let saved = order;
  let creates = 0;
  start('/order', (url, options) => {
    if (url.pathname === '/api/products') return response({ data: [product, banana] });
    if (options.method === 'POST') {
      creates++;
      if (creates === 1) {
        saved = { ...order, ...JSON.parse(options.body) };
        throw new TypeError('Connection lost after saving.');
      }
      saved = { ...saved, version: 2, items: [{ productid: 7, quantity: 5, unitprice: 1.25 }], subtotal: 6.25, tax: .31, total: 6.56 };
      return response({ data: [saved] }, 201);
    }
    return response({ data: [saved] });
  });
  await screen.findByRole('option', { name: '🍎 Apple' });
  fireEvent.change(screen.getByLabelText('Product'), { target: { value: '7' } });
  fireEvent.change(screen.getByLabelText('Quantity to add'), { target: { value: '2' } });
  fireEvent.click(screen.getByRole('button', { name: 'Add item' }));
  fireEvent.change(screen.getByLabelText('Product'), { target: { value: '9' } });
  fireEvent.change(screen.getByLabelText('Quantity to add'), { target: { value: '4' } });
  fireEvent.click(screen.getByRole('button', { name: 'Create order' }));
  const retry = await screen.findByRole('button', { name: 'Retry original order' });
  expect(screen.getByRole('alert')).toHaveTextContent('Connection lost after saving.');
  expect(screen.getByLabelText('Quantity for Apple')).toBeDisabled();
  expect(screen.getByLabelText('Product')).toBeDisabled();
  expect(screen.getByRole('button', { name: 'Create order' })).toBeDisabled();
  expect(requests('POST')).toHaveLength(1);
  const original = requests('POST')[0][1];
  expect(original.headers['Idempotency-Key']).toMatch(/^[0-9a-f-]{36}$/i);
  expect(JSON.parse(original.body).items).toEqual([{ productid: 7, quantity: 2 }]);
  fireEvent.click(retry);
  await screen.findByText('Recovered order 8. Review its current saved details before editing.');
  await waitFor(() => expect(screen.getByRole('button', { name: 'Update order' })).toBeEnabled());
  expect(requests('POST')).toHaveLength(2);
  expect(requests('POST')[1][1].headers['Idempotency-Key']).toBe(original.headers['Idempotency-Key']);
  expect(requests('POST')[1][1].body).toBe(original.body);
  expect(screen.getByLabelText('Quantity for Apple')).toHaveValue(5);
  expect(screen.getByLabelText('Product')).toHaveValue('');
  expect(screen.getByLabelText('Quantity to add')).toHaveValue('1');
  expect(screen.queryByRole('button', { name: 'Retry original order' })).not.toBeInTheDocument();
});

it('keeps an unavailable pending order protected until explicit discard clears the whole draft', async () => {
  const banana = { ...product, ID: 9, name: 'Banana', symbol: '🍌' };
  let creates = 0;
  start('/order', (url, options) => {
    if (url.pathname === '/api/products') return response({ data: [product, banana] });
    if (options.method === 'POST') {
      creates++;
      if (creates === 1) return response({ data: [] }, 201);
      if (creates === 2) return response({ error: { message: 'The original order was deleted. Review orders before creating another.', kind: 'idempotency_unavailable' } }, 409);
      return response({ data: [order] }, 201);
    }
    return response({ data: [order] });
  });
  await screen.findByRole('option', { name: '🍎 Apple' });
  fireEvent.change(screen.getByLabelText('Product'), { target: { value: '7' } });
  fireEvent.click(screen.getByRole('button', { name: 'Add item' }));
  fireEvent.change(screen.getByLabelText('Product'), { target: { value: '9' } });
  fireEvent.change(screen.getByLabelText('Quantity to add'), { target: { value: '4' } });
  fireEvent.click(screen.getByRole('button', { name: 'Create order' }));
  fireEvent.click(await screen.findByRole('button', { name: 'Retry original order' }));
  await screen.findByText('The original order was deleted. Review orders before creating another.');
  expect(screen.queryByRole('button', { name: 'Reload latest' })).not.toBeInTheDocument();
  window.confirm.mockReturnValue(false);
  fireEvent.click(screen.getByRole('button', { name: 'Discard pending order' }));
  expect(screen.getByLabelText('Product')).toHaveValue('9');
  expect(screen.getByLabelText('Quantity to add')).toHaveValue('4');
  expect(screen.getByLabelText('Product')).toBeDisabled();
  expect(window.confirm).toHaveBeenLastCalledWith(expect.stringContaining('could create a duplicate'));
  const originalKey = requests('POST')[0][1].headers['Idempotency-Key'];
  window.confirm.mockReturnValue(true);
  fireEvent.click(screen.getByRole('button', { name: 'Discard pending order' }));
  expect(screen.getByLabelText('Product')).toHaveValue('');
  expect(screen.getByLabelText('Quantity to add')).toHaveValue('1');
  expect(screen.queryByLabelText('Quantity for Apple')).not.toBeInTheDocument();
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Create order' })).toBeEnabled();
  fireEvent.change(screen.getByLabelText('Product'), { target: { value: '7' } });
  fireEvent.click(screen.getByRole('button', { name: 'Add item' }));
  fireEvent.click(screen.getByRole('button', { name: 'Create order' }));
  await screen.findByText('Successfully created order 8.');
  expect(requests('POST')[2][1].headers['Idempotency-Key']).not.toBe(originalKey);
});

it('uses Enter to add an order item and confirms discarding an unsubmitted add-item draft when saving', async () => {
  let saved = order;
  start('/order', (url, options) => {
    if (url.pathname === '/api/products') return response({ data: [product] });
    if (options.method === 'POST') { saved = { ...order, ...JSON.parse(options.body) }; return response({ data: [saved] }); }
    return response({ data: [saved] });
  });
  await screen.findByRole('option', { name: '🍎 Apple' });
  fireEvent.change(screen.getByLabelText('Product'), { target: { value: '7' } });
  fireEvent.change(screen.getByLabelText('Quantity to add'), { target: { value: '2' } });
  fireEvent.keyDown(screen.getByLabelText('Quantity to add'), { key: 'Enter', code: 'Enter' });
  expect(screen.getByLabelText('Quantity for Apple')).toHaveValue(2);
  expect(requests('POST')).toHaveLength(0);
  fireEvent.change(screen.getByLabelText('Quantity to add'), { target: { value: 'invalid draft' } });
  fireEvent.click(screen.getByRole('button', { name: 'Create order' }));
  await screen.findByText('Successfully created order 8.');
  expect(window.confirm).toHaveBeenCalledWith(expect.stringContaining('Save without the pending item?'));
  expect(JSON.parse(requests('POST')[0][1].body).items).toEqual([{ productid: 7, quantity: 2 }]);
  await waitFor(() => expect(screen.getByRole('button', { name: 'Update order' })).toBeEnabled());
});

it('preserves a pending item when saving is canceled and discards it only with consent after a successful save', async () => {
  const banana = { ...product, ID: 9, name: 'Banana', symbol: '🍌' };
  start('/order?id=8', (url, options) => {
    if (url.pathname === '/api/products') return response({ data: [product, banana] });
    if (options.method === 'PUT') return response({ data: [{ ...order, ...JSON.parse(options.body), version: 2 }] });
    return response({ data: url.searchParams.has('id') ? [order] : [] });
  });
  await screen.findByLabelText('Quantity for Apple');
  fireEvent.change(screen.getByLabelText('Product'), { target: { value: '9' } });
  fireEvent.change(screen.getByLabelText('Quantity to add'), { target: { value: '4' } });
  window.confirm.mockReturnValue(false);
  fireEvent.click(screen.getByRole('button', { name: 'Update order' }));
  expect(window.confirm).toHaveBeenCalledWith(expect.stringContaining('Save without the pending item?'));
  expect(requests('PUT')).toHaveLength(0);
  expect(screen.getByLabelText('Product')).toHaveValue('9');
  expect(screen.getByLabelText('Quantity to add')).toHaveValue('4');
  window.confirm.mockReturnValue(true);
  fireEvent.click(screen.getByRole('button', { name: 'Update order' }));
  await screen.findByText('Successfully updated order 8.');
  expect(JSON.parse(requests('PUT')[0][1].body).items).toEqual([{ productid: 7, quantity: 2 }]);
  expect(screen.getByLabelText('Product')).toHaveValue('');
  expect(screen.getByLabelText('Quantity to add')).toHaveValue('1');
  window.confirm.mockClear();
  fireEvent.click(screen.getByRole('link', { name: 'Back to orders' }));
  await screen.findByRole('heading', { name: 'Orders' });
  expect(window.confirm).not.toHaveBeenCalled();
});

it('loads order items, resets item changes, recovers from save failure, and deletes an order', async () => {
  start('/order?id=8', (url, options) => {
    if (url.pathname === '/api/products') return response({ data: [{ ...product, price: 2.5 }] });
    if (options.method === 'PUT') return response({ error: { message: 'Not enough stock.' } }, 409);
    if (options.method === 'DELETE') return response({});
    return response({ data: url.searchParams.has('id') ? [order] : [] });
  });
  await screen.findByLabelText('Quantity for Apple');
  expect(screen.getByText('$1.25')).toBeInTheDocument();
  expect(screen.getByLabelText('Payment method')).toHaveValue('mock');
  fireEvent.click(screen.getByRole('button', { name: 'Remove Apple' }));
  expect(screen.queryByLabelText('Quantity for Apple')).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: 'Reset changes' }));
  expect(screen.getByLabelText('Quantity for Apple')).toHaveValue(2);
  fireEvent.change(screen.getByLabelText('Quantity for Apple'), { target: { value: '3' } });
  fireEvent.click(screen.getByRole('button', { name: 'Update order' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('Not enough stock.');
  expect(screen.getByRole('button', { name: 'Update order' })).toBeEnabled();
  expect(JSON.parse(requests('PUT')[0][1].body)).toEqual({ ID: 8, version: 1, ownerid: 1, items: [{ productid: 7, quantity: 3 }], paymentinfo: { cash: false } });
  fireEvent.click(screen.getByRole('button', { name: 'Delete order' }));
  await screen.findByRole('heading', { name: 'Orders' });
  expect(requests('DELETE')[0][0]).toBe('/api/orders?id=8&version=1');
  await screen.findByText('No orders found.');
});

it('pages exact multiples without blank pages, handles Previous, and refreshes from the server', async () => {
  const products = Array.from({ length: 40 }, (_, index) => ({ ...product, ID: index + 1, name: `Fruit ${index + 1}` }));
  start('/products', url => {
    const offset = Number(url.searchParams.get('offset'));
    const limit = Number(url.searchParams.get('limit'));
    return response({ data: products.slice(offset, offset + limit) }, 200, 'products=1-40/40');
  });
  await screen.findByText('Fruit 1');
  expect(fetch).toHaveBeenCalledTimes(1);
  expect(screen.getByRole('button', { name: 'Previous' })).toBeDisabled();
  fireEvent.click(screen.getByRole('button', { name: 'Next' }));
  await screen.findByText('Fruit 40');
  expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled();
  expect(screen.queryByText('Fruit 1')).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: 'Previous' }));
  await screen.findByText('Fruit 1');
  fireEvent.click(screen.getByRole('button', { name: 'Refresh list' }));
  await waitFor(() => expect(fetch).toHaveBeenCalledTimes(4));
  await screen.findByText('Fruit 1');
  fireEvent.change(screen.getByLabelText('Page size'), { target: { value: '50' } });
  fireEvent.click(screen.getByRole('button', { name: 'Apply filters' }));
  await screen.findByText('Showing 1–40 of 40 products');
  expect(screen.getByText('Fruit 40')).toBeInTheDocument();
  expect(fetch.mock.calls[4][0]).toBe('/api/products?offset=0&limit=51&sort=id&order=asc');
});

it('can refresh an empty list after records are created', async () => {
  let data = [];
  start('/products', () => response({ data }));
  await screen.findByText('No products found.');
  data = [product];
  fireEvent.click(screen.getByRole('button', { name: 'Refresh list' }));
  await screen.findByText('Apple');
  expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled();
  expect(fetch).toHaveBeenCalledTimes(2);
});

it('ignores an old record response after navigating to a different record', async () => {
  let finishFirst;
  const newer = { ...user, ID: 24, name: 'Customer Twenty Four' };
  start('/user?id=23', url => url.searchParams.get('id') === '23'
    ? new Promise(resolve => { finishFirst = resolve; })
    : response({ data: [newer] }));
  await waitFor(() => expect(finishFirst).toBeTypeOf('function'));
  act(() => {
    window.history.pushState({}, '', '/user?id=24');
    window.dispatchEvent(new PopStateEvent('popstate'));
  });
  await screen.findByDisplayValue(newer.name);
  await act(async () => { finishFirst(response({ data: [user] })); });
  expect(screen.getByLabelText('Username')).toHaveValue(newer.name);
  expect(screen.queryByDisplayValue(user.name)).not.toBeInTheDocument();
});

it('keeps customer product views read-only and hides user administration', async () => {
  localStorage.setItem('token', JSON.stringify(`header.${btoa(JSON.stringify({ UserID: 17, UserRole: 'customer' }))}.signature`));
  start('/product?id=7', () => response({ data: [product] }));
  await screen.findByDisplayValue('Apple');
  expect(screen.queryByRole('button', { name: 'Update product' })).not.toBeInTheDocument();
  expect(screen.getByLabelText('Stock')).toBeDisabled();
  expect(screen.queryByRole('link', { name: 'Users' })).not.toBeInTheDocument();
  act(() => {
    window.history.pushState({}, '', '/users');
    window.dispatchEvent(new PopStateEvent('popstate'));
  });
  expect(screen.getByText('User administration requires an administrator account.')).toBeInTheDocument();
  expect(fetch).toHaveBeenCalledTimes(1);
});

it('clears an expired or rejected session when the API returns unauthorized', async () => {
  start('/products', () => response({ error: { message: 'Session expired.' } }, 401));
  await screen.findByRole('heading', { name: 'Log in' });
  expect(localStorage.getItem('token')).toBeNull();
});

it('logs in successfully and uses the shared session for subsequent API calls', async () => {
  const token = JSON.parse(localStorage.getItem('token'));
  localStorage.clear();
  start('/products', url => url.pathname === '/api/users/login'
    ? response({ token }) : response({ data: [product] }));
  fireEvent.change(screen.getByLabelText('Username'), { target: { value: 'admin' } });
  fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'DemoPass1!' } });
  fireEvent.click(screen.getByRole('button', { name: 'Log in' }));
  await screen.findByText('Apple');
  expect(JSON.parse(localStorage.getItem('token'))).toBe(token);
  expect(fetch.mock.calls[1][1].headers.Authorization).toBe(`Bearer ${token}`);
});

it('lets keyboard users reach login controls and focuses described errors before making a request', async () => {
  localStorage.clear();
  start('/products', () => response({}));
  const keyboard = userEvent.setup();
  await keyboard.tab();
  expect(screen.getByLabelText('Username')).toHaveFocus();
  await keyboard.tab();
  expect(screen.getByLabelText('Password')).toHaveFocus();
  await keyboard.tab();
  expect(screen.getByRole('button', { name: 'Log in' })).toHaveFocus();
  await keyboard.keyboard('{Enter}');
  expect(screen.getByLabelText('Username')).toHaveFocus();
  expect(screen.getByLabelText('Username')).toHaveAccessibleDescription('Enter your username.');
  expect(screen.getByLabelText('Password')).toHaveAccessibleDescription('Enter your password.');
  expect(fetch).not.toHaveBeenCalled();
  await keyboard.type(screen.getByLabelText('Username'), 'admin');
  expect(screen.getByLabelText('Username')).not.toHaveAttribute('aria-invalid');
});

it('associates every product error with its input and clears errors on correction or reset', async () => {
  start('/product?id=7', () => response({ data: [product] }));
  await screen.findByDisplayValue('Apple');
  fireEvent.change(screen.getByLabelText('Name'), { target: { value: ' ' } });
  fireEvent.change(screen.getByLabelText('Price ($)'), { target: { value: '1.001' } });
  fireEvent.change(screen.getByLabelText('Stock'), { target: { value: '-1' } });
  fireEvent.click(screen.getByRole('button', { name: 'Update product' }));
  expect(screen.getByLabelText('Name')).toHaveFocus();
  expect(screen.getByLabelText('Name')).toHaveAccessibleDescription('Enter a name.');
  expect(screen.getByLabelText('Price ($)')).toHaveAccessibleDescription(/at most two decimal places/);
  expect(screen.getByLabelText('Stock')).toHaveAccessibleDescription(/Stock is a manual count.*Stock must be a non-negative whole number/);
  expect(requests('PUT')).toHaveLength(0);
  fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'Apple' } });
  expect(screen.getByLabelText('Name')).not.toHaveAttribute('aria-invalid');
  fireEvent.click(screen.getByRole('button', { name: 'Reset changes' }));
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  expect(screen.getByLabelText('Price ($)')).not.toHaveAttribute('aria-describedby');
  expect(screen.getByLabelText('Stock')).toHaveAccessibleDescription('Stock is a manual count. Creating an order does not change it.');
});

it('keeps password guidance associated when showing a UTF-8 length error', async () => {
  start('/user?id=23', () => response({ data: [user] }));
  await screen.findByDisplayValue(user.name);
  const password = `${'é'.repeat(36)}1!`;
  fireEvent.change(screen.getByLabelText('Password'), { target: { value: password } });
  fireEvent.change(screen.getByLabelText('Confirm password'), { target: { value: password } });
  fireEvent.click(screen.getByRole('button', { name: 'Update user' }));
  expect(screen.getByLabelText('Password')).toHaveFocus();
  expect(screen.getByLabelText('Password')).toHaveAccessibleDescription(/Non-ASCII characters can use more than one byte.*Password must contain 8–72 UTF-8 bytes/);
  expect(requests('PUT')).toHaveLength(0);
});

it.each(['Password', 'Confirm password'])('clears a corrected password mismatch when editing %s without clearing unrelated errors', async field => {
  start('/user?id=23', () => response({ data: [user] }));
  await screen.findByDisplayValue(user.name);
  fireEvent.change(screen.getByLabelText('Username'), { target: { value: '' } });
  fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'Password1!' } });
  fireEvent.change(screen.getByLabelText('Confirm password'), { target: { value: 'Different1!' } });
  fireEvent.click(screen.getByRole('button', { name: 'Update user' }));
  expect(screen.getByLabelText('Confirm password')).toHaveAccessibleDescription('Passwords must match.');
  fireEvent.change(screen.getByLabelText(field), { target: { value: field === 'Password' ? 'Different1!' : 'Password1!' } });
  expect(screen.getByLabelText('Confirm password')).not.toHaveAttribute('aria-invalid');
  expect(screen.getByLabelText('Confirm password')).not.toHaveAttribute('aria-describedby');
  expect(screen.getByLabelText('Username')).toHaveAccessibleDescription('Enter a username.');
  expect(requests('PUT')).toHaveLength(0);
});

it.each([
  ['1!', 'Password must contain 8–72 UTF-8 bytes.'],
  ['Password!', 'Password must contain a number.'],
  ['Password1', 'Password must contain a special character such as !, @, #, or ?.'],
])('preserves password policy errors when the confirmation is corrected to %s', async (password, message) => {
  start('/user?id=23', () => response({ data: [user] }));
  await screen.findByDisplayValue(user.name);
  fireEvent.change(screen.getByLabelText('Password'), { target: { value: password } });
  fireEvent.change(screen.getByLabelText('Confirm password'), { target: { value: 'Different1!' } });
  fireEvent.click(screen.getByRole('button', { name: 'Update user' }));
  fireEvent.change(screen.getByLabelText('Confirm password'), { target: { value: password } });
  expect(screen.getByLabelText('Confirm password')).not.toHaveAttribute('aria-invalid');
  expect(screen.getByLabelText('Password')).toHaveAttribute('aria-invalid', 'true');
  expect(screen.getByLabelText('Password')).toHaveAccessibleDescription(expect.stringContaining(message));
  expect(screen.getByRole('alert')).toHaveTextContent(message);
  expect(requests('PUT')).toHaveLength(0);
});

it('focuses add-item and saved-quantity errors and gives order rows proper headings', async () => {
  start('/order', () => response({ data: [product] }));
  await screen.findByRole('option', { name: '🍎 Apple' });
  fireEvent.click(screen.getByRole('button', { name: 'Create order' }));
  expect(screen.getByLabelText('Product')).toHaveFocus();
  expect(screen.getByLabelText('Product')).toHaveAccessibleDescription('Add at least one item.');
  fireEvent.change(screen.getByLabelText('Product'), { target: { value: '7' } });
  fireEvent.change(screen.getByLabelText('Quantity to add'), { target: { value: '0' } });
  fireEvent.click(screen.getByRole('button', { name: 'Add item' }));
  expect(screen.getByLabelText('Quantity to add')).toHaveFocus();
  expect(screen.getByLabelText('Quantity to add')).toHaveAccessibleDescription('Quantity must be a whole number from 1 to 1000000.');
  fireEvent.change(screen.getByLabelText('Quantity to add'), { target: { value: '2' } });
  fireEvent.click(screen.getByRole('button', { name: 'Add item' }));
  expect(screen.getByRole('rowheader', { name: '🍎 Apple' })).toHaveAttribute('scope', 'row');
  expect(screen.getByRole('region', { name: 'Order items' })).toHaveAttribute('tabindex', '0');
  expect(screen.getByRole('columnheader', { name: 'Quantity' })).toHaveAttribute('scope', 'col');
  fireEvent.change(screen.getByLabelText('Quantity for Apple'), { target: { value: '0' } });
  fireEvent.click(screen.getByRole('button', { name: 'Create order' }));
  expect(screen.getByLabelText('Quantity for Apple')).toHaveFocus();
  expect(screen.getByLabelText('Quantity for Apple')).toHaveAccessibleDescription('Quantity must be a whole number from 1 to 1000000.');
  expect(requests('POST')).toHaveLength(0);
});

it('preserves existing order errors while validating and adding another product', async () => {
  const banana = { ...product, ID: 9, name: 'Banana', symbol: '🍌' };
  start('/order', () => response({ data: [product, banana] }));
  await screen.findByRole('option', { name: '🍎 Apple' });
  fireEvent.change(screen.getByLabelText('Product'), { target: { value: '7' } });
  fireEvent.click(screen.getByRole('button', { name: 'Add item' }));
  fireEvent.change(screen.getByLabelText('Quantity for Apple'), { target: { value: '0' } });
  fireEvent.change(screen.getByLabelText('Account'), { target: { value: '' } });
  fireEvent.click(screen.getByRole('button', { name: 'Create order' }));
  expect(screen.getByLabelText('Quantity for Apple')).toHaveAttribute('aria-invalid', 'true');
  expect(screen.getByLabelText('Account')).toHaveAttribute('aria-invalid', 'true');

  fireEvent.change(screen.getByLabelText('Product'), { target: { value: '9' } });
  fireEvent.change(screen.getByLabelText('Quantity to add'), { target: { value: '0' } });
  fireEvent.click(screen.getByRole('button', { name: 'Add item' }));
  expect(screen.getByLabelText('Quantity to add')).toHaveFocus();
  expect(screen.getByLabelText('Quantity for Apple')).toHaveAccessibleDescription('Quantity must be a whole number from 1 to 1000000.');
  expect(screen.getByLabelText('Account')).toHaveAccessibleDescription('Choose an account.');

  fireEvent.change(screen.getByLabelText('Quantity to add'), { target: { value: '2' } });
  fireEvent.click(screen.getByRole('button', { name: 'Add item' }));
  expect(screen.getByLabelText('Quantity for Banana')).toHaveValue(2);
  expect(screen.getByLabelText('Quantity to add')).not.toHaveAttribute('aria-invalid');
  expect(screen.getByLabelText('Quantity for Apple')).toHaveAttribute('aria-invalid', 'true');
  expect(screen.getByLabelText('Quantity for Apple')).toHaveAccessibleDescription('Quantity must be a whole number from 1 to 1000000.');
  expect(screen.getByLabelText('Account')).toHaveAttribute('aria-invalid', 'true');

  // Adding to the invalid row itself can correct it; only that row's error should clear.
  fireEvent.change(screen.getByLabelText('Product'), { target: { value: '7' } });
  fireEvent.click(screen.getByRole('button', { name: 'Add item' }));
  expect(screen.getByLabelText('Quantity for Apple')).toHaveValue(1);
  expect(screen.getByLabelText('Quantity for Apple')).not.toHaveAttribute('aria-invalid');
  expect(screen.getByLabelText('Account')).toHaveAccessibleDescription('Choose an account.');
  expect(requests('POST')).toHaveLength(0);
});

it('offers a described reload action for conflicting edits while preserving the editable draft', async () => {
  let latest = product;
  start('/product?id=7', (url, options) => options.method === 'PUT'
    ? response({ error: { message: 'Another editor changed this product.', kind: 'edit_conflict' } }, 409)
    : response({ data: [latest] }));
  await screen.findByDisplayValue('Apple');
  fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'My draft' } });
  fireEvent.click(screen.getByRole('button', { name: 'Update product' }));
  const reload = await screen.findByRole('button', { name: 'Reload latest' });
  expect(reload).toHaveAccessibleDescription(/Reloading discards your unsaved changes/);
  expect(screen.getByLabelText('Name')).toBeEnabled();
  expect(screen.getByLabelText('Name')).toHaveValue('My draft');
  expect(screen.getByRole('button', { name: 'Update product' })).toBeDisabled();
  expect(screen.getByRole('button', { name: 'Delete product' })).toBeDisabled();
  window.confirm.mockReturnValueOnce(false);
  fireEvent.click(reload);
  expect(screen.getByLabelText('Name')).toHaveValue('My draft');
  latest = { ...product, version: 2, name: 'Latest saved apple' };
  fireEvent.click(reload);
  await screen.findByDisplayValue('Latest saved apple');
  expect(screen.getByRole('button', { name: 'Update product' })).toBeEnabled();
});

it.each([
  ['product', product, 'Name', 'My draft apple', 'Latest saved apple', { name: 'Latest saved apple' }],
  ['user', user, 'Username', 'My draft account', 'Latest saved account', { name: 'Latest saved account' }],
  ['order', order, 'Quantity for Apple', 3, 5, { items: [{ productid: 7, quantity: 5, unitprice: 1.25 }] }],
])('preserves a %s draft after stale deletion and requires reload before deleting the newer version', async (singular, record, label, draft, latestValue, changes) => {
  const resource = `${singular}s`;
  let latest = record;
  let deleteAttempts = 0;
  start(`/${singular}?id=${record.ID}`, (url, options) => {
    if (singular === 'order' && url.pathname === '/api/products') return response({ data: [product] });
    if (options.method === 'DELETE') {
      deleteAttempts++;
      return deleteAttempts === 1
        ? response({ error: { message: 'This record changed since you loaded it. Reload before deleting.', kind: 'edit_conflict' } }, 409)
        : response({});
    }
    return response({ data: url.searchParams.has('id') ? [latest] : [] });
  });
  const input = await screen.findByLabelText(label);
  await waitFor(() => expect(input).toBeEnabled());
  fireEvent.change(input, { target: { value: String(draft) } });

  window.confirm.mockReturnValueOnce(false);
  fireEvent.click(screen.getByRole('button', { name: `Delete ${singular}` }));
  expect(requests('DELETE')).toHaveLength(0);
  expect(input).toHaveValue(draft);

  fireEvent.click(screen.getByRole('button', { name: `Delete ${singular}` }));
  const reload = await screen.findByRole('button', { name: 'Reload latest' });
  expect(await screen.findByRole('alert')).toHaveTextContent('Reload before deleting.');
  expect(requests('DELETE')[0][0]).toBe(`/api/${resource}?id=${record.ID}&version=1`);
  expect(input).toHaveValue(draft);
  expect(input).toBeEnabled();
  expect(screen.getByRole('button', { name: `Update ${singular}` })).toBeDisabled();
  expect(screen.getByRole('button', { name: `Delete ${singular}` })).toBeDisabled();

  latest = { ...record, ...changes, version: 2 };
  window.confirm.mockReturnValueOnce(false);
  fireEvent.click(reload);
  expect(input).toHaveValue(draft);
  expect(screen.getByRole('button', { name: `Delete ${singular}` })).toBeDisabled();
  fireEvent.click(reload);
  await waitFor(() => expect(screen.getByLabelText(label)).toHaveValue(latestValue));
  expect(screen.getByRole('button', { name: `Delete ${singular}` })).toBeEnabled();
  fireEvent.click(screen.getByRole('button', { name: `Delete ${singular}` }));
  await screen.findByRole('heading', { name: resource[0].toUpperCase() + resource.slice(1), exact: true });
  expect(requests('DELETE')).toHaveLength(2);
  expect(requests('DELETE')[1][0]).toBe(`/api/${resource}?id=${record.ID}&version=2`);
});

it.each([
  ['/product?id=7', 'Stock', '1e2', '100', 'products', product],
  ['/order?id=8', 'Quantity for Apple', '2e0', '2', 'orders', order],
])('protects invalid integer drafts and accepts reverted values in %s', async (path, label, invalid, original, resource, record) => {
  start(path, url => response({ data: url.pathname === '/api/products' ? [product] : [record] }));
  const input = await screen.findByLabelText(label);
  await waitFor(() => expect(input).toBeEnabled());
  fireEvent.change(input, { target: { value: invalid } });
  window.confirm.mockReturnValue(false);
  fireEvent.click(screen.getByRole('link', { name: `Back to ${resource}` }));
  await waitFor(() => expect(window.confirm).toHaveBeenCalledTimes(1));
  expect(input.value).toBe(invalid);
  fireEvent.change(input, { target: { value: original } });
  window.confirm.mockClear();
  fireEvent.click(screen.getByRole('link', { name: `Back to ${resource}` }));
  await screen.findByRole('heading', { name: resource === 'products' ? 'Products' : 'Orders' });
  expect(window.confirm).not.toHaveBeenCalled();
});
