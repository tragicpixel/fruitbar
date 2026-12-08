import React, { useState } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { act, cleanup, render, waitFor } from '@testing-library/react';
import { createMemoryRouter, Route, RouterProvider, Routes } from 'react-router-dom';
import useToken, { AuthProvider } from '../App/useToken';
import useRecordEditor from './useRecordEditor';
import { UnsavedChangesProvider } from './UnsavedChanges';

const empty = () => ({ name: '' });
const decode = record => ({ name: record.name });
const initial = { ID: 7, version: 1, name: 'Apple' };
const routers = [];
function setup(updateError, { path = '/product?id=7', initialEntries = [path], initialIndex, extraDirty = false, normalizeForm, decodeForm = decode, idempotentCreate = false } = {}) {
  const api = {
    read: vi.fn().mockResolvedValue({ data: [initial] }),
    create: vi.fn().mockResolvedValue({ data: [initial] }),
    update: vi.fn().mockRejectedValue(updateError),
    remove: vi.fn(),
  };
  let current;
  let setExtraDirty;
  let setToken;
  function Editor() {
    setToken = useToken().setToken;
    const [additionalDirty, setAdditionalDirty] = useState(extraDirty);
    setExtraDirty = setAdditionalDirty;
    current = useRecordEditor({ singular: 'product', api, empty, decode: decodeForm, extraDirty: additionalDirty, normalizeForm, idempotentCreate });
    return null;
  }
  const router = createMemoryRouter([{
    path: '*',
    element: <AuthProvider><UnsavedChangesProvider><Routes>
      <Route path="/product" element={<Editor />} />
      <Route path="*" element={<p>Destination</p>} />
    </Routes></UnsavedChangesProvider></AuthProvider>,
  }], { initialEntries, initialIndex });
  routers.push(router);
  render(<RouterProvider router={router} />);
  return { result: { get current() { return current; } }, api, router, setExtraDirty: value => setExtraDirty(value), setToken: value => setToken(value) };
}
beforeEach(() => {
  vi.spyOn(window, 'confirm').mockReturnValue(true);
  localStorage.clear();
  localStorage.setItem('token', JSON.stringify(`header.${btoa(JSON.stringify({ UserID: 1, UserRole: 'admin' }))}.signature`));
});
afterEach(() => {
  cleanup();
  routers.splice(0).forEach(router => router.dispose());
  vi.restoreAllMocks();
});

it('preserves a stale draft, blocks further writes, and reloads only after confirming discard', async () => {
  const stale = Object.assign(new Error('Another session changed this record. Reload before saving.'), { status: 409, kind: 'edit_conflict' });
  const { result, api } = setup(stale);
  await waitFor(() => expect(result.current.loaded).toBe(true));
  act(() => result.current.setForm({ name: 'My unsaved edit' }));
  await act(() => result.current.save(result.current.form));
  expect(api.update).toHaveBeenLastCalledWith(expect.any(String), { ID: 7, version: 1, name: 'My unsaved edit' });
  expect(result.current.conflict).toBe(true);
  expect(result.current.form.name).toBe('My unsaved edit');
  expect(result.current.record.version).toBe(1);
  expect(result.current.dirty).toBe(true);
  await act(async () => {
    await result.current.save(result.current.form);
    await result.current.remove();
  });
  expect(api.update).toHaveBeenCalledTimes(1);
  expect(api.remove).not.toHaveBeenCalled();

  const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
  act(() => result.current.reload());
  expect(api.read).toHaveBeenCalledTimes(1);
  expect(result.current.form.name).toBe('My unsaved edit');
  confirm.mockReturnValue(true);
  api.read.mockResolvedValue({ data: [{ ...initial, version: 2, name: 'Other session edit' }] });
  act(() => result.current.reload());
  await waitFor(() => expect(result.current.record?.version).toBe(2));
  expect(result.current.form.name).toBe('Other session edit');
  expect(result.current.conflict).toBe(false);
  expect(result.current.error).toBe('');

  api.update.mockResolvedValue({ data: [{ ...initial, version: 3, name: 'Reviewed edit' }] });
  act(() => result.current.setForm({ name: 'Reviewed edit' }));
  await act(() => result.current.save(result.current.form));
  expect(api.update).toHaveBeenLastCalledWith(expect.any(String), { ID: 7, version: 2, name: 'Reviewed edit' });
  expect(result.current.record.version).toBe(3);
  expect(result.current.dirty).toBe(false);
});

it('does not confuse other conflict responses with stale edits', async () => {
  const { result } = setup(Object.assign(new Error('Username already exists.'), { status: 409 }));
  await waitFor(() => expect(result.current.loaded).toBe(true));
  act(() => result.current.setForm({ name: 'A different name' }));
  await act(() => result.current.save(result.current.form));
  expect(result.current.conflict).toBe(false);
  expect(result.current.form.name).toBe('A different name');
  expect(result.current.error).toBe('Username already exists.');
  expect(result.current.dirty).toBe(true);
});

it('refuses an update when the loaded record has no safe version', async () => {
  const { result, api } = setup();
  await waitFor(() => expect(result.current.loaded).toBe(true));
  api.read.mockResolvedValue({ data: [{ ID: 7, name: 'Unversioned record' }] });
  act(() => result.current.reload());
  await waitFor(() => expect(result.current.form.name).toBe('Unversioned record'));
  await act(() => result.current.save(result.current.form));
  expect(api.update).not.toHaveBeenCalled();
  expect(result.current.conflict).toBe(true);
});

it.each([undefined, 0, -1, 1.5, Number.MAX_SAFE_INTEGER + 1, '1'])('refuses deletion with an unusable loaded version: %s', async version => {
  const { result, api } = setup();
  await waitFor(() => expect(result.current.loaded).toBe(true));
  api.read.mockResolvedValue({ data: [{ ...initial, version, name: 'Invalid version' }] });
  act(() => result.current.reload());
  await waitFor(() => expect(result.current.form.name).toBe('Invalid version'));
  await act(() => result.current.remove());
  expect(api.remove).not.toHaveBeenCalled();
  expect(window.confirm).not.toHaveBeenCalled();
  expect(result.current.error).toBe('The record has no usable version. Reload before deleting.');
  expect(result.current.conflict).toBe(true);
});

it('keeps a stale-delete conflict through reset and uses the reloaded version only after review', async () => {
  const { result, api, router } = setup();
  await waitFor(() => expect(result.current.loaded).toBe(true));
  act(() => result.current.setForm({ name: 'Unsaved draft' }));
  api.remove.mockRejectedValueOnce(Object.assign(new Error('Reload before deleting.'), { status: 409, kind: 'edit_conflict' }));
  await act(() => result.current.remove());
  expect(api.remove).toHaveBeenLastCalledWith(expect.any(String), '7', 1);
  expect(result.current.conflict).toBe(true);
  expect(result.current.form.name).toBe('Unsaved draft');
  expect(result.current.record).toEqual(initial);
  expect(result.current.dirty).toBe(true);
  expect(router.state.location.search).toBe('?id=7');
  await act(() => result.current.remove());
  expect(api.remove).toHaveBeenCalledOnce();

  act(() => result.current.reset());
  expect(result.current.form.name).toBe(initial.name);
  expect(result.current.conflict).toBe(true);
  await act(async () => {
    await result.current.save(result.current.form);
    await result.current.remove();
  });
  expect(api.update).not.toHaveBeenCalled();
  expect(api.remove).toHaveBeenCalledOnce();

  api.read.mockResolvedValue({ data: [{ ...initial, version: 2, name: 'Latest saved apple' }] });
  act(() => result.current.reload());
  await waitFor(() => expect(result.current.record?.version).toBe(2));
  expect(result.current.form.name).toBe('Latest saved apple');
  expect(result.current.conflict).toBe(false);
  await act(() => result.current.remove());
  expect(api.remove).toHaveBeenLastCalledWith(expect.any(String), '7', 2);
  expect(router.state.location.pathname).toBe('/products');
});

it('keeps other deletion failures retryable without losing the draft', async () => {
  const { result, api, router } = setup();
  await waitFor(() => expect(result.current.loaded).toBe(true));
  act(() => result.current.setForm({ name: 'Unsaved draft' }));
  api.remove.mockRejectedValueOnce(Object.assign(new Error('Product is referenced by an order.'), { status: 409 }));
  await act(() => result.current.remove());
  expect(result.current.conflict).toBe(false);
  expect(result.current.error).toBe('Product is referenced by an order.');
  expect(result.current.form.name).toBe('Unsaved draft');
  expect(result.current.dirty).toBe(true);
  expect(router.state.location.pathname).toBe('/product');
  await act(() => result.current.remove());
  expect(api.remove).toHaveBeenCalledTimes(2);
  expect(router.state.location.pathname).toBe('/products');
});

it('blocks duplicate deletions before React commits the busy state', async () => {
  const { result, api } = setup();
  await waitFor(() => expect(result.current.loaded).toBe(true));
  let resolve;
  api.remove.mockReturnValue(new Promise(done => { resolve = done; }));
  let first;
  await act(async () => {
    first = result.current.remove();
    await result.current.remove();
  });
  expect(api.remove).toHaveBeenCalledOnce();
  expect(window.confirm).toHaveBeenCalledOnce();
  await act(async () => { resolve(); await first; });
});

it('does not prompt for clean drafts, reverted values, or hash-only navigation', async () => {
  const { result, router } = setup();
  await waitFor(() => expect(result.current.loaded).toBe(true));
  expect(result.current.dirty).toBe(false);
  const cleanUnload = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(cleanUnload);
  expect(cleanUnload.defaultPrevented).toBe(false);
  act(() => result.current.setForm({ name: 'Changed' }));
  await act(() => router.navigate('/product?id=7#main-content'));
  expect(window.confirm).not.toHaveBeenCalled();
  act(() => result.current.setForm({ name: initial.name }));
  expect(result.current.dirty).toBe(false);
  await act(() => router.navigate('/products'));
  expect(router.state.location.pathname).toBe('/products');
  expect(window.confirm).not.toHaveBeenCalled();
});

it('keeps a dirty draft after canceling a route change and leaves after accepting it', async () => {
  const { result, router } = setup();
  await waitFor(() => expect(result.current.loaded).toBe(true));
  act(() => result.current.setForm({ name: 'Unsaved apple' }));
  window.confirm.mockReturnValue(false);
  await act(() => router.navigate('/product?id=8'));
  expect(router.state.location.search).toBe('?id=7');
  expect(result.current.form.name).toBe('Unsaved apple');
  expect(result.current.dirty).toBe(true);
  expect(window.confirm).toHaveBeenCalledTimes(1);
  window.confirm.mockReturnValue(true);
  await act(() => router.navigate('/products'));
  expect(router.state.location.pathname).toBe('/products');
  expect(window.confirm).toHaveBeenCalledTimes(2);
});

it('guards backward and forward history navigation using the router', async () => {
  const { result, router } = setup(undefined, {
    initialEntries: ['/products', '/product?id=7', '/users'], initialIndex: 1,
  });
  await waitFor(() => expect(result.current.loaded).toBe(true));
  act(() => result.current.setForm({ name: 'Unsaved apple' }));
  window.confirm.mockReturnValue(false);
  await act(() => router.navigate(-1));
  expect(router.state.location.pathname).toBe('/product');
  await act(() => router.navigate(1));
  expect(router.state.location.pathname).toBe('/product');
  expect(window.confirm).toHaveBeenCalledTimes(2);
  window.confirm.mockReturnValue(true);
  await act(() => router.navigate(-1));
  expect(router.state.location.pathname).toBe('/products');
});

it('protects reload and reset only while dirty and preserves canceled reset errors', async () => {
  const { result } = setup();
  await waitFor(() => expect(result.current.loaded).toBe(true));
  act(() => {
    result.current.setForm({ name: 'Unsaved apple' });
    result.current.setError('A previous request failed.');
  });
  const dirtyUnload = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(dirtyUnload);
  expect(dirtyUnload.defaultPrevented).toBe(true);
  window.confirm.mockReturnValue(false);
  let accepted;
  act(() => { accepted = result.current.reset(); });
  expect(accepted).toBe(false);
  expect(result.current.form.name).toBe('Unsaved apple');
  expect(result.current.error).toBe('A previous request failed.');
  window.confirm.mockReturnValue(true);
  act(() => { accepted = result.current.reset(); });
  expect(accepted).toBe(true);
  expect(result.current.form.name).toBe(initial.name);
  expect(result.current.error).toBe('');
  expect(result.current.dirty).toBe(false);
  window.confirm.mockClear();
  act(() => { accepted = result.current.reset(); });
  expect(accepted).toBe(true);
  expect(window.confirm).not.toHaveBeenCalled();
  const cleanUnload = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(cleanUnload);
  expect(cleanUnload.defaultPrevented).toBe(false);
});

it('tracks auxiliary draft controls and accepts normalized reverted numeric values', async () => {
  const normalizeForm = form => ({ ...form, quantity: Number(form.quantity) });
  const { result, setExtraDirty } = setup(undefined, {
    decodeForm: record => ({ name: record.name, quantity: 2 }), normalizeForm,
  });
  await waitFor(() => expect(result.current.loaded).toBe(true));
  act(() => result.current.setForm({ name: initial.name, quantity: '3' }));
  expect(result.current.dirty).toBe(true);
  act(() => result.current.setForm({ name: initial.name, quantity: '2' }));
  expect(result.current.dirty).toBe(false);
  act(() => setExtraDirty(true));
  expect(result.current.dirty).toBe(true);
  window.confirm.mockReturnValue(false);
  act(() => expect(result.current.reset()).toBe(false));
  expect(result.current.dirty).toBe(true);
  act(() => setExtraDirty(false));
  expect(result.current.dirty).toBe(false);
});

it('returns a saved record and navigates after creation without a discard prompt', async () => {
  const { result, api, router } = setup(undefined, { path: '/product' });
  act(() => result.current.setForm({ name: 'Apple' }));
  expect(result.current.dirty).toBe(true);
  let saved;
  await act(async () => { saved = await result.current.save(result.current.form); });
  expect(saved).toEqual(initial);
  expect(api.create).toHaveBeenCalledOnce();
  expect(router.state.location.search).toBe('?id=7');
  expect(result.current.dirty).toBe(false);
  expect(window.confirm).not.toHaveBeenCalled();
});

it('keeps failed writes dirty and successful deletion needs only its deletion confirmation', async () => {
  const { result, api, router } = setup(new Error('Service unavailable.'));
  await waitFor(() => expect(result.current.loaded).toBe(true));
  act(() => result.current.setForm({ name: 'Unsaved apple' }));
  let saved;
  await act(async () => { saved = await result.current.save(result.current.form); });
  expect(saved).toBeUndefined();
  expect(result.current.dirty).toBe(true);
  expect(result.current.form.name).toBe('Unsaved apple');
  const unload = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(unload);
  expect(unload.defaultPrevented).toBe(true);
  await act(() => result.current.remove());
  expect(api.remove).toHaveBeenCalledOnce();
  expect(router.state.location.pathname).toBe('/products');
  expect(window.confirm).toHaveBeenCalledTimes(1);
  expect(window.confirm).toHaveBeenCalledWith('Delete product 7? This cannot be undone.');
});

it('retries an uncertain create with its original key and copied payload even if the draft changes', async () => {
  const { result, api, router } = setup(undefined, { path: '/product', idempotentCreate: true });
  const latest = { ...initial, version: 3, name: 'Current saved record' };
  api.create.mockRejectedValueOnce(new TypeError('Connection lost.')).mockResolvedValueOnce({ data: [latest] });
  api.read.mockResolvedValue({ data: [latest] });
  const draft = { name: 'Original draft', items: [{ quantity: 2 }] };
  act(() => result.current.setForm(draft));
  await act(() => result.current.save(draft));
  expect(api.create).toHaveBeenCalledOnce();
  const key = api.create.mock.calls[0][2].idempotencyKey;
  expect(key).toMatch(/^[0-9a-f-]{36}$/i);
  expect(result.current.pendingCreate).toBeTruthy();
  expect(result.current.dirty).toBe(true);
  draft.items[0].quantity = 99;
  act(() => result.current.setForm({ name: 'Changed draft' }));
  await act(() => result.current.save(result.current.form));
  expect(api.create).toHaveBeenCalledOnce();
  expect(result.current.error).toContain('Retry original order');
  await act(() => result.current.retryCreate());
  expect(api.create.mock.calls[1]).toEqual([expect.any(String), { name: 'Original draft', items: [{ quantity: 2 }] }, { idempotencyKey: key }]);
  expect(router.state.location.search).toBe('?id=7');
  expect(result.current.record).toEqual(latest);
  expect(result.current.form.name).toBe(latest.name);
  expect(result.current.pendingCreate).toBeNull();
  expect(result.current.dirty).toBe(false);
  expect(window.confirm).not.toHaveBeenCalled();
});

it('blocks two submissions before React commits the busy state', async () => {
  const { result, api } = setup(undefined, { path: '/product', idempotentCreate: true });
  let resolve;
  api.create.mockReturnValue(new Promise(done => { resolve = done; }));
  let first;
  await act(async () => {
    first = result.current.save({ name: 'Apple' });
    await result.current.save({ name: 'Apple' });
  });
  expect(api.create).toHaveBeenCalledOnce();
  await act(async () => { resolve({ data: [initial] }); await first; });
  expect(result.current.pendingCreate).toBeNull();
});

it.each([{ data: [] }, { data: null }, { data: [{ ID: 7 }] }, { data: [{ ID: 'invalid', version: 1 }] }])('retains an uncertain request after an invalid success envelope %j', async response => {
  const { result, api, router } = setup(undefined, { path: '/product', idempotentCreate: true });
  api.create.mockResolvedValueOnce(response).mockResolvedValueOnce({ data: [initial] });
  await act(() => result.current.save({ name: 'Apple' }));
  const key = api.create.mock.calls[0][2].idempotencyKey;
  expect(result.current.pendingCreate).toBeTruthy();
  expect(router.state.location.search).toBe('');
  expect(result.current.message).toBe('');
  await act(() => result.current.retryCreate());
  expect(api.create.mock.calls[1][2].idempotencyKey).toBe(key);
  expect(result.current.record).toEqual(initial);
});

it.each(['idempotency_conflict', 'idempotency_unavailable'])('keeps recovery after %s until the user explicitly discards it', async kind => {
  const { result, api } = setup(undefined, { path: '/product', idempotentCreate: true });
  api.create.mockRejectedValueOnce(new Error('Connection lost.'))
    .mockRejectedValueOnce(Object.assign(new Error('Review the original order before creating another.'), { status: 409, kind }))
    .mockRejectedValueOnce(new Error('Connection lost again.'));
  await act(() => result.current.save({ name: 'Apple' }));
  const originalKey = api.create.mock.calls[0][2].idempotencyKey;
  await act(() => result.current.retryCreate());
  expect(result.current.conflict).toBe(false);
  expect(result.current.pendingCreate).toBeTruthy();
  expect(result.current.error).toBe('Review the original order before creating another.');
  window.confirm.mockReturnValue(false);
  act(() => expect(result.current.reset()).toBe(false));
  expect(result.current.pendingCreate).toBeTruthy();
  expect(window.confirm).toHaveBeenCalledWith(expect.stringContaining('duplicate'));
  window.confirm.mockReturnValue(true);
  act(() => expect(result.current.reset()).toBe(true));
  expect(result.current.pendingCreate).toBeNull();
  await act(() => result.current.save({ name: 'New order' }));
  expect(api.create.mock.calls[2][2].idempotencyKey).not.toBe(originalKey);
});

it('lets a definite initial validation rejection be corrected without freezing the form', async () => {
  const { result, api } = setup(undefined, { path: '/product', idempotentCreate: true });
  api.create.mockRejectedValueOnce(Object.assign(new Error('Invalid owner.'), { status: 400 }))
    .mockResolvedValueOnce({ data: [initial] });
  await act(() => result.current.save({ name: 'First' }));
  expect(result.current.pendingCreate).toBeNull();
  const rejectedKey = api.create.mock.calls[0][2].idempotencyKey;
  await act(() => result.current.save({ name: 'Corrected' }));
  expect(api.create.mock.calls[1][1]).toEqual({ name: 'Corrected' });
  expect(api.create.mock.calls[1][2].idempotencyKey).not.toBe(rejectedKey);
});

it('does not reuse a pending create across account changes or a new route visit', async () => {
  const { result, api, router, setToken } = setup(undefined, { path: '/product', idempotentCreate: true });
  api.create.mockRejectedValue(new Error('Connection lost.'));
  await act(() => result.current.save({ name: 'First account' }));
  const firstKey = api.create.mock.calls[0][2].idempotencyKey;
  const token = `header.${btoa(JSON.stringify({ UserID: 2, UserRole: 'admin' }))}.signature`;
  act(() => setToken(token));
  await waitFor(() => expect(result.current.pendingCreate).toBeNull());
  await act(() => result.current.save({ name: 'Second account' }));
  const secondKey = api.create.mock.calls[1][2].idempotencyKey;
  expect(secondKey).not.toBe(firstKey);
  expect(api.create.mock.calls[1][0]).toBe(token);
  await act(() => router.navigate('/products'));
  expect(window.confirm).toHaveBeenCalledWith(expect.stringContaining('order may already exist'));
  await act(() => router.navigate('/product'));
  await act(() => result.current.save({ name: 'New visit' }));
  expect(api.create.mock.calls[2][2].idempotencyKey).not.toBe(secondKey);
});
