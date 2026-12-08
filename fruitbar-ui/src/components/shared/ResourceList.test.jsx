import React from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { BrowserRouter } from 'react-router-dom';
import { AuthProvider } from '../App/useToken';
import ListProducts from '../ListProducts/ListProducts';
import ListUsers from '../ListUsers/ListUsers';
import ListOrders from '../ListOrders/ListOrders';

const timestamp = '2026-12-08T10:00:00Z';
const apple = { ID: 7, name: 'Apple', symbol: '🍎', price: 1.25, numInStock: 100, UpdatedAt: timestamp };
const products = Array.from({ length: 65 }, (_, index) => ({ ...apple, ID: (index + 1) * 3, name: `Fruit ${index + 1}` }));
function response(data, count = data.length, status = 200) {
  return { ok: status < 400, status, headers: new Headers({ 'Content-Range': `records=0-0/${count}` }), json: async () => status < 400 ? { data } : { error: { message: 'Could not load records.' } } };
}
function setRole(role) {
  localStorage.setItem('token', JSON.stringify(`header.${btoa(JSON.stringify({ UserID: 17, UserRole: role }))}.signature`));
}
function start(path, Component, handler) {
  window.history.replaceState({}, '', path);
  vi.stubGlobal('fetch', vi.fn(async (url, options) => handler(new URL(url, 'http://localhost'), options)));
  return render(<AuthProvider><BrowserRouter><Component /></BrowserRouter></AuthProvider>);
}
function navigate(path) {
  act(() => { window.history.pushState({}, '', path); window.dispatchEvent(new PopStateEvent('popstate')); });
}
function lastQuery() { return Object.fromEntries(new URL(fetch.mock.calls.at(-1)[0], 'http://localhost').searchParams); }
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

it.each(['admin', 'employee'])('lets an %s filter orders by owner and total', async role => {
  setRole(role);
  start('/orders', ListOrders, () => response([{ ID: 5, ownerid: 17, total: 5, items: [], UpdatedAt: timestamp }], 1));
  await screen.findByText('Showing 1–1 of 1 orders');
  expect(screen.queryByLabelText('Search orders')).not.toBeInTheDocument();
  fireEvent.change(screen.getByLabelText('Owner ID'), { target: { value: '17' } });
  fireEvent.change(screen.getByLabelText('Sort by'), { target: { value: 'total' } });
  fireEvent.change(screen.getByLabelText('Sort direction'), { target: { value: 'desc' } });
  fireEvent.click(screen.getByRole('button', { name: 'Apply filters' }));
  await waitFor(() => expect(lastQuery().owner_id).toBe('17'));
  expect(lastQuery()).toEqual({ offset: '0', limit: '21', sort: 'total', order: 'desc', owner_id: '17' });
});

it('keeps customer orders scoped by the server without exposing an owner filter', async () => {
  setRole('customer');
  start('/orders?owner_id=999&sort=total&order=desc', ListOrders, () => response([], 0));
  await screen.findByText('No orders found.');
  expect(screen.queryByLabelText('Owner ID')).not.toBeInTheDocument();
  expect(lastQuery()).toEqual({ offset: '0', limit: '21', sort: 'total', order: 'desc' });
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

it('connects invalid owner filters to their control, focuses them, and clears the error when corrected', async () => {
  start('/orders', ListOrders, () => response([], 0));
  await screen.findByText('No orders found.');
  const owner = screen.getByLabelText('Owner ID');
  fireEvent.change(owner, { target: { value: '-1' } });
  fireEvent.click(screen.getByRole('button', { name: 'Apply filters' }));
  expect(owner).toHaveFocus();
  expect(owner).toHaveAttribute('aria-invalid', 'true');
  expect(owner).toHaveAccessibleDescription('Owner ID must be a positive integer.');
  expect(fetch).toHaveBeenCalledTimes(1);
  fireEvent.change(owner, { target: { value: '17' } });
  expect(owner).not.toHaveAttribute('aria-invalid');
  fireEvent.click(screen.getByRole('button', { name: 'Apply filters' }));
  await waitFor(() => expect(lastQuery().owner_id).toBe('17'));
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
});

it('rejects an incomplete numeric owner filter but lets an actually empty field clear the filter', async () => {
  start('/orders?owner_id=17', ListOrders, () => response([], 0));
  await screen.findByText('No orders found.');
  const owner = screen.getByLabelText('Owner ID');
  fireEvent.change(owner, { target: { value: '' } });
  // Browsers expose incomplete numbers such as "1e" as value="" with badInput=true.
  const validity = owner.validity;
  let badInput = true;
  vi.spyOn(owner, 'validity', 'get').mockImplementation(() => ({ ...validity, badInput }));
  fireEvent.click(screen.getByRole('button', { name: 'Apply filters' }));
  expect(owner).toHaveFocus();
  expect(owner).toHaveAttribute('aria-invalid', 'true');
  expect(owner).toHaveAccessibleDescription('Owner ID must be a positive integer.');
  expect(fetch).toHaveBeenCalledTimes(1);
  expect(new URLSearchParams(window.location.search).get('owner_id')).toBe('17');

  badInput = false;
  fireEvent.click(screen.getByRole('button', { name: 'Apply filters' }));
  await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2));
  expect(lastQuery()).not.toHaveProperty('owner_id');
  expect(owner).not.toHaveAttribute('aria-invalid');
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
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
