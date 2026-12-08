import React, { useState } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { act, cleanup, render, waitFor } from '@testing-library/react';
import { createMemoryRouter, Route, RouterProvider, Routes } from 'react-router-dom';
import { AuthProvider } from '../App/useToken';
import useRecordEditor from './useRecordEditor';
import { UnsavedChangesProvider } from './UnsavedChanges';

const empty = () => ({ name: '' });
const decode = record => ({ name: record.name });
const initial = { ID: 7, version: 1, name: 'Apple' };
const routers = [];
function setup(updateError, { path = '/product?id=7', initialEntries = [path], initialIndex, extraDirty = false, normalizeForm, decodeForm = decode } = {}) {
  const api = {
    read: vi.fn().mockResolvedValue({ data: [initial] }),
    create: vi.fn().mockResolvedValue({ data: [initial] }),
    update: vi.fn().mockRejectedValue(updateError),
    remove: vi.fn(),
  };
  let current;
  let setExtraDirty;
  function Editor() {
    const [additionalDirty, setAdditionalDirty] = useState(extraDirty);
    setExtraDirty = setAdditionalDirty;
    current = useRecordEditor({ singular: 'product', api, empty, decode: decodeForm, extraDirty: additionalDirty, normalizeForm });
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
  return { result: { get current() { return current; } }, api, router, setExtraDirty: value => setExtraDirty(value) };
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
