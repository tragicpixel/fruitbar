import React from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { BrowserRouter } from 'react-router-dom';
import { AuthProvider } from '../App/useToken';
import ListProducts from '../ListProducts/ListProducts';
import ListUsers from '../ListUsers/ListUsers';
import ListOrders from '../ListOrders/ListOrders';

const timestamp = '2026-12-08T10:00:00Z';
const apple = { ID: 7, name: 'Apple', symbol: '🍎', price: 1.25, numInStock: 100, UpdatedAt: timestamp };
const products = Array.from({ length: 65 }, (_, index) => ({ ...apple, ID: (index + 1) * 3, name: `Fruit ${index + 1}` }));
const accounts = [{ ID: 17, name: 'Alex Customer' }, { ID: 23, name: 'Jamie Customer' }];
function response(data, count = data.length, status = 200) {
  return { ok: status < 400, status, headers: new Headers({ 'Content-Range': `records=0-0/${count}` }), json: async () => status < 400 ? { data } : { error: { message: 'Could not load records.' } } };
}
function setRole(role) {
  localStorage.setItem('token', JSON.stringify(`header.${btoa(JSON.stringify({ UserID: 17, UserRole: role }))}.signature`));
}
function accountResponse(url) {
  const selected = url.searchParams.get('id');
  return response(selected ? accounts.filter(account => String(account.ID) === selected) : accounts);
}
function start(path, Component, handler, accountHandler = accountResponse) {
  window.history.replaceState({}, '', path);
  vi.stubGlobal('fetch', vi.fn(async (url, options) => {
    const parsed = new URL(url, 'http://localhost');
    return parsed.pathname === '/api/users/accounts' ? accountHandler(parsed, options) : handler(parsed, options);
  }));
  return render(<AuthProvider><BrowserRouter><Component /></BrowserRouter></AuthProvider>);
}
function navigate(path) {
  act(() => { window.history.pushState({}, '', path); window.dispatchEvent(new PopStateEvent('popstate')); });
}
function recordRequests() { return fetch.mock.calls.filter(([url]) => new URL(url, 'http://localhost').pathname !== '/api/users/accounts'); }
function lastQuery() { return Object.fromEntries(new URL(recordRequests().at(-1)[0], 'http://localhost').searchParams); }
beforeEach(() => { localStorage.clear(); setRole('admin'); });
afterEach(() => { cleanup(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

it('applies literal product search and sorting explicitly, resets offset, and clears filters', async () => {
  start('/products?offset=20&limit=20&sort=id&order=asc', ListProducts, url => {
    if (url.searchParams.has('q')) return response([{ ...apple, name: 'Apple & Pear' }], 1);
    const offset = Number(url.searchParams.get('offset'));
    return response(products.slice(offset, offset + Number(url.searchParams.get('limit'))), products.length);
  });
  await screen.findByText('Showing 21–40 of 65 products');
  fireEvent.change(screen.getByLabelText('Search products'), { target: { value: ' Apple & Pear ' } });
  fireEvent.change(screen.getByLabelText('Sort by'), { target: { value: 'price' } });
  fireEvent.change(screen.getByLabelText('Sort direction'), { target: { value: 'desc' } });
  expect(fetch).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByRole('button', { name: 'Apply filters' }));
  await screen.findByText('Apple & Pear');
  expect(lastQuery()).toEqual({ offset: '0', limit: '21', q: ' Apple & Pear ', sort: 'price', order: 'desc' });
  expect(Object.fromEntries(new URLSearchParams(window.location.search))).toEqual({ offset: '0', limit: '20', sort: 'price', order: 'desc', q: ' Apple & Pear ' });
  expect(screen.getByText('Showing 1–1 of 1 products')).toBeInTheDocument();
  fireEvent.change(screen.getByLabelText('Page size'), { target: { value: '50' } });
  fireEvent.click(screen.getByRole('button', { name: 'Apply filters' }));
  await waitFor(() => expect(lastQuery().limit).toBe('51'));
  fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
  await screen.findByText('Showing 1–20 of 65 products');
  expect(lastQuery()).toEqual({ offset: '0', limit: '21', sort: 'id', order: 'asc' });
  expect(screen.getByLabelText('Search products')).toHaveValue('');
  expect(screen.getByLabelText('Page size')).toHaveValue('20');
});

it('hydrates user filters from the URL and sends the selected role and sort', async () => {
  start('/users?offset=20&limit=50&q=Alex&role=employee&sort=name&order=desc', ListUsers, url => response([
    { ID: 23, name: 'Alex', role: url.searchParams.get('role'), UpdatedAt: timestamp },
  ], 21));
  await screen.findByText('Alex');
  expect(screen.getByLabelText('Search users')).toHaveValue('Alex');
  expect(screen.getByLabelText('Role')).toHaveValue('employee');
  expect(screen.getByLabelText('Sort by')).toHaveValue('name');
  expect(screen.getByLabelText('Sort direction')).toHaveValue('desc');
  expect(lastQuery()).toEqual({ offset: '20', limit: '51', sort: 'name', order: 'desc', q: 'Alex', role: 'employee' });
  fireEvent.change(screen.getByLabelText('Role'), { target: { value: 'customer' } });
  fireEvent.click(screen.getByRole('button', { name: 'Apply filters' }));
  await waitFor(() => expect(lastQuery().role).toBe('customer'));
  expect(lastQuery().offset).toBe('0');
});

it.each(['admin', 'employee'])('lets an %s filter orders by named account and total', async role => {
  setRole(role);
  start('/orders?offset=20', ListOrders, () => response([{ ID: 5, ownerid: 17, ownername: 'Alex Customer', total: 5, items: [], UpdatedAt: timestamp }], 21));
  await screen.findByText('Showing 21–21 of 21 orders');
  await waitFor(() => expect(screen.getByLabelText('Account')).toBeEnabled());
  expect(screen.getByRole('columnheader', { name: 'Account' })).toBeInTheDocument();
  expect(screen.getByRole('cell', { name: 'Alex Customer' })).toBeInTheDocument();
  expect(screen.queryByRole('cell', { name: '17' })).not.toBeInTheDocument();
  expect(screen.getByLabelText('Account')).not.toBeRequired();
  expect(screen.getByRole('option', { name: 'All accounts' })).toBeInTheDocument();
  expect(screen.queryByLabelText('Search orders')).not.toBeInTheDocument();
  fireEvent.change(screen.getByLabelText('Account'), { target: { value: '17' } });
  expect(recordRequests()).toHaveLength(1);
  fireEvent.change(screen.getByLabelText('Sort by'), { target: { value: 'total' } });
  fireEvent.change(screen.getByLabelText('Sort direction'), { target: { value: 'desc' } });
  fireEvent.click(screen.getByRole('button', { name: 'Apply filters' }));
  await waitFor(() => expect(lastQuery().owner_id).toBe('17'));
  expect(lastQuery()).toEqual({ offset: '0', limit: '21', sort: 'total', order: 'desc', owner_id: '17' });
  expect(new URLSearchParams(window.location.search).get('offset')).toBe('0');
});

it('keeps customer orders named and server-scoped without exposing an account lookup', async () => {
  setRole('customer');
  start('/orders?owner_id=999&sort=total&order=desc', ListOrders, () => response([{ ID: 5, ownerid: 17, ownername: 'Alex Customer', total: 5, items: [], UpdatedAt: timestamp }], 1));
  await screen.findByText('Showing 1–1 of 1 orders');
  expect(screen.getByRole('cell', { name: 'Alex Customer' })).toBeInTheDocument();
  expect(screen.queryByLabelText('Account')).not.toBeInTheDocument();
  expect(screen.queryByLabelText('Search accounts')).not.toBeInTheDocument();
  expect(fetch).toHaveBeenCalledTimes(1);
  expect(lastQuery()).toEqual({ offset: '0', limit: '21', sort: 'total', order: 'desc' });
});

it('shows an unavailable account without substituting its raw ID', async () => {
  setRole('customer');
  start('/orders', ListOrders, () => response([{ ID: 5, ownerid: 17, total: 5, items: [], UpdatedAt: timestamp }]));
  expect(await screen.findByRole('cell', { name: 'Account unavailable' })).toBeInTheDocument();
  expect(screen.queryByRole('cell', { name: '17' })).not.toBeInTheDocument();
});

it('preserves filters across offset pagination and restores controls on URL navigation', async () => {
  start('/products?q=Fruit&sort=name&order=desc&offset=0&limit=20', ListProducts, url => {
    const offset = Number(url.searchParams.get('offset'));
    return response(products.slice(offset, offset + Number(url.searchParams.get('limit'))), products.length);
  });
  await screen.findByText('Showing 1–20 of 65 products');
  fireEvent.click(screen.getByRole('button', { name: 'Next' }));
  await screen.findByText('Showing 21–40 of 65 products');
  expect(lastQuery()).toEqual({ offset: '20', limit: '21', sort: 'name', order: 'desc', q: 'Fruit' });
  fireEvent.click(screen.getByRole('button', { name: 'Previous' }));
  await screen.findByText('Showing 1–20 of 65 products');
  navigate('/products?offset=50&limit=50&q=Other&sort=stock&order=asc');
  await screen.findByText('Showing 51–65 of 65 products');
  expect(screen.getByLabelText('Search products')).toHaveValue('Other');
  expect(screen.getByLabelText('Sort by')).toHaveValue('stock');
  expect(screen.getByLabelText('Page size')).toHaveValue('50');
  fireEvent.change(screen.getByLabelText('Page size'), { target: { value: '100' } });
  fireEvent.click(screen.getByRole('button', { name: 'Apply filters' }));
  await screen.findByText('Showing 1–65 of 65 products');
  expect(lastQuery().offset).toBe('0');
  expect(lastQuery().limit).toBe('101');
});

it('aborts and ignores stale list responses when the URL changes', async () => {
  let finishOld;
  let oldSignal;
  start('/products?q=Apple', ListProducts, (url, options) => {
    if (url.searchParams.get('q') === 'Apple') {
      oldSignal = options.signal;
      return new Promise(resolve => { finishOld = resolve; });
    }
    return response([{ ...apple, ID: 8, name: 'Orange', symbol: '🍊' }], 1);
  });
  await waitFor(() => expect(finishOld).toBeTypeOf('function'));
  navigate('/products?q=Orange&sort=price&order=desc');
  await screen.findByText('Orange');
  expect(oldSignal.aborted).toBe(true);
  await act(async () => { finishOld(response([apple], 99)); });
  expect(screen.queryByText('Apple')).not.toBeInTheDocument();
  expect(screen.getByText('Showing 1–1 of 1 products')).toBeInTheDocument();
  expect(screen.getByLabelText('Search products')).toHaveValue('Orange');
});

it.each(['offset=-1', 'sort=unknown', 'limit=0'])('recovers from an invalid URL (%s) without sending an invalid request', async query => {
  start(`/products?${query}`, ListProducts, () => response([apple], 1));
  await screen.findByRole('alert');
  expect(fetch).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
  await screen.findByText('Apple');
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  expect(lastQuery()).toEqual({ offset: '0', limit: '21', sort: 'id', order: 'asc' });
});

it.each(['-1', '1e', '1.5', '9007199254740992', 'invalid'])('rejects malformed account URL %s without looking it up and recovers with a valid choice', async value => {
  start(`/orders?owner_id=${value}`, ListOrders, () => response([], 0));
  expect(await screen.findByRole('alert')).toHaveTextContent('Choose a valid account.');
  const owner = screen.getByLabelText('Account');
  await waitFor(() => expect(owner).toBeEnabled());
  fireEvent.click(screen.getByRole('button', { name: 'Apply filters' }));
  expect(owner).toHaveFocus();
  expect(owner).toHaveAttribute('aria-invalid', 'true');
  expect(owner).toHaveAccessibleDescription('Choose a valid account.');
  expect(recordRequests()).toHaveLength(0);
  expect(fetch.mock.calls.every(([url]) => !new URL(url, 'http://localhost').searchParams.has('id'))).toBe(true);
  fireEvent.change(owner, { target: { value: '17' } });
  expect(owner).not.toHaveAttribute('aria-invalid');
  fireEvent.click(screen.getByRole('button', { name: 'Apply filters' }));
  await waitFor(() => expect(lastQuery().owner_id).toBe('17'));
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
});

it('allows All accounts to clear the applied account filter', async () => {
  start('/orders?owner_id=17', ListOrders, () => response([], 0));
  await screen.findByText('No orders found.');
  const owner = screen.getByLabelText('Account');
  await waitFor(() => expect(owner).toBeEnabled());
  expect(owner).toHaveValue('17');
  fireEvent.change(owner, { target: { value: '' } });
  fireEvent.click(screen.getByRole('button', { name: 'Apply filters' }));
  await waitFor(() => expect(recordRequests()).toHaveLength(2));
  expect(lastQuery()).not.toHaveProperty('owner_id');
  expect(new URLSearchParams(window.location.search).has('owner_id')).toBe(false);
  expect(owner).not.toHaveAttribute('aria-invalid');
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
});

it('restores a bookmarked account name and selection across URL navigation and retains it during account search', async () => {
  const saved = { ID: 99, name: 'Saved customer' };
  start('/orders?owner_id=00099&offset=20', ListOrders, () => response([], 0), url => {
    if (url.searchParams.get('id') === '99') return response([saved]);
    return accountResponse(url);
  });
  const picker = screen.getByLabelText('Account');
  await screen.findByRole('option', { name: saved.name });
  expect(picker).toHaveValue('99');
  expect(lastQuery().owner_id).toBe('99');
  fireEvent.change(screen.getByLabelText('Search accounts'), { target: { value: 'Alex' } });
  fireEvent.click(screen.getByRole('button', { name: 'Find accounts' }));
  await waitFor(() => expect(picker).toBeEnabled());
  expect(picker).toHaveValue('99');
  expect(within(picker).getByRole('option', { name: saved.name })).toBeInTheDocument();
  fireEvent.change(picker, { target: { value: '17' } });
  fireEvent.click(screen.getByRole('button', { name: 'Apply filters' }));
  await waitFor(() => expect(lastQuery().owner_id).toBe('17'));
  expect(lastQuery().offset).toBe('0');
  navigate('/orders?owner_id=00099&offset=20');
  await waitFor(() => expect(picker).toHaveValue('99'));
  await screen.findByRole('option', { name: saved.name });
  expect(lastQuery().owner_id).toBe('99');
  expect(lastQuery().offset).toBe('20');
});

it('clears picker selection, search, paging, and lookup errors even when the applied URL is unchanged', async () => {
  const accountRequests = [];
  start('/orders?offset=0&limit=20&sort=id&order=asc', ListOrders, () => response([], 0), url => {
    const query = Object.fromEntries(url.searchParams);
    accountRequests.push(query);
    if (query.q === 'offline') return response([], 0, 503);
    if (query.id) return accountResponse(url);
    if (Number(query.offset) > 0) return response([accounts[1]], 51);
    return response([accounts[0]], 51);
  });
  await screen.findByRole('option', { name: accounts[0].name });
  fireEvent.change(screen.getByLabelText('Account'), { target: { value: '17' } });
  fireEvent.click(screen.getByRole('button', { name: 'Next accounts' }));
  await screen.findByRole('option', { name: accounts[1].name });
  expect(screen.getByLabelText('Account')).toHaveValue('17');
  fireEvent.change(screen.getByLabelText('Search accounts'), { target: { value: 'offline' } });
  fireEvent.click(screen.getByRole('button', { name: 'Find accounts' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('Could not load accounts.');
  fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
  await waitFor(() => expect(screen.getByLabelText('Account')).toBeEnabled());
  expect(screen.getByLabelText('Account')).toHaveValue('');
  expect(screen.getByLabelText('Search accounts')).toHaveValue('');
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  expect(accountRequests.at(-1)).toEqual({ q: '', offset: '0', limit: '50' });
  expect(screen.getByRole('button', { name: 'Previous accounts' })).toBeDisabled();
  expect(recordRequests()).toHaveLength(2);
  expect(lastQuery()).not.toHaveProperty('owner_id');
});

it('exposes invalid URL controls and keyboard-accessible table scrolling with row and column headings', async () => {
  start('/products?sort=unknown', ListProducts, () => response([apple], 1));
  await screen.findByRole('alert');
  expect(screen.getByLabelText('Sort by')).toHaveAccessibleDescription('Choose a valid sort field.');
  fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
  await screen.findByText('Apple');
  expect(screen.getByLabelText('Sort by')).not.toHaveAttribute('aria-invalid');
  expect(screen.getByRole('columnheader', { name: 'Product' })).toHaveAttribute('scope', 'col');
  expect(screen.getByRole('rowheader', { name: '7' })).toHaveAttribute('scope', 'row');
  screen.getByRole('button', { name: 'Refresh list' }).focus();
  const keyboard = userEvent.setup();
  await keyboard.tab();
  expect(screen.getByRole('region', { name: 'Products table' })).toHaveFocus();
  await keyboard.tab();
  expect(screen.getByRole('link', { name: 'View / edit product 7' })).toHaveFocus();
});
