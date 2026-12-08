import React from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { act, cleanup, renderHook, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { AuthProvider } from '../App/useToken';
import useRecordEditor from './useRecordEditor';

const empty = () => ({ name: '' });
const decode = record => ({ name: record.name });
const initial = { ID: 7, version: 1, name: 'Apple' };
function wrapper({ children }) {
  return <AuthProvider><MemoryRouter initialEntries={['/product?id=7']}>{children}</MemoryRouter></AuthProvider>;
}
function setup(updateError) {
  const api = {
    read: vi.fn().mockResolvedValue({ data: [initial] }),
    update: vi.fn().mockRejectedValue(updateError),
    remove: vi.fn(),
  };
  const hook = renderHook(() => useRecordEditor({ singular: 'product', api, empty, decode }), { wrapper });
  return { ...hook, api };
}
beforeEach(() => {
  localStorage.clear();
  localStorage.setItem('token', JSON.stringify(`header.${btoa(JSON.stringify({ UserID: 1, UserRole: 'admin' }))}.signature`));
});
afterEach(() => { cleanup(); vi.restoreAllMocks(); });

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
});

it('does not confuse other conflict responses with stale edits', async () => {
  const { result } = setup(Object.assign(new Error('Username already exists.'), { status: 409 }));
  await waitFor(() => expect(result.current.loaded).toBe(true));
  act(() => result.current.setForm({ name: 'A different name' }));
  await act(() => result.current.save(result.current.form));
  expect(result.current.conflict).toBe(false);
  expect(result.current.form.name).toBe('A different name');
  expect(result.current.error).toBe('Username already exists.');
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
