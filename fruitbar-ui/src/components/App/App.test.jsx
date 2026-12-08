import React from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import App from './App';
const timestamp = '2026-12-08T10:00:00Z';
const product = { ID: 7, name: 'Apple', symbol: '🍎', price: 1.25, numInStock: 100, CreatedAt: timestamp, UpdatedAt: timestamp };
const user = { ID: 23, name: 'Customer Twenty Three', role: 'customer', CreatedAt: timestamp, UpdatedAt: timestamp };
const order = { ID: 8, ownerid: 1, paymentinfo: { cash: false }, items: [{ productid: 7, quantity: 2, unitprice: 1.25 }], subtotal: 2.5, tax: 0.13, total: 2.63, CreatedAt: timestamp, UpdatedAt: timestamp };
function response(body, status = 200, range) {
  return { ok: status < 400, status, headers: new Headers(range ? { 'Content-Range': range } : {}), json: async () => body };
}
function start(path, handler) {
  window.history.replaceState({}, '', path);
  vi.stubGlobal('fetch', vi.fn(async (url, options) => handler(new URL(url, 'http://localhost'), options)));
  return render(<App />);
}
function requests(method) { return fetch.mock.calls.filter(([, options]) => options.method === method); }
beforeEach(() => {
  localStorage.clear();
  localStorage.setItem('token', JSON.stringify(`header.${btoa(JSON.stringify({ UserID: 1, UserRole: 'admin' }))}.signature`));
  vi.spyOn(window, 'confirm').mockReturnValue(true);
});
afterEach(() => { cleanup(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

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
  expect(requests('PUT')).toHaveLength(0);
  fireEvent.click(screen.getByRole('button', { name: 'Reset changes' }));
  fireEvent.click(screen.getByRole('button', { name: 'Update user' }));
  await waitFor(() => expect(requests('PUT')).toHaveLength(1));
  expect(JSON.parse(requests('PUT')[0][1].body)).toEqual({ ID: 23, name: user.name, role: 'customer' });
  await screen.findByText('Successfully updated user 23.');
});

it('saves zero stock and removes a product without a stuck progress message', async () => {
  start('/product?id=7', (url, options) => {
    if (options.method === 'PUT') return response({ data: [{ ...product, ...JSON.parse(options.body) }] });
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
  expect(requests('DELETE')[0][0]).toBe('/api/products?id=7');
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

it('uses Enter to add an order item and ignores an unsubmitted add-item draft when saving', async () => {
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
  expect(JSON.parse(requests('POST')[0][1].body).items).toEqual([{ productid: 7, quantity: 2 }]);
  await waitFor(() => expect(screen.getByRole('button', { name: 'Update order' })).toBeEnabled());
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
  expect(JSON.parse(requests('PUT')[0][1].body)).toEqual({ ID: 8, ownerid: 1, items: [{ productid: 7, quantity: 3 }], paymentinfo: { cash: false } });
  fireEvent.click(screen.getByRole('button', { name: 'Delete order' }));
  await screen.findByRole('heading', { name: 'Orders' });
  expect(requests('DELETE')[0][0]).toBe('/api/orders?id=8');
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
