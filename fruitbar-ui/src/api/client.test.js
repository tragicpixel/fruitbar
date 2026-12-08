import { afterEach, expect, it, vi } from 'vitest';
import { readSingleUser, readUsersPage, readUsersList, deleteUser } from './UserAPI';
import { createOrder } from './OrderAPI';
import { request } from './client';
function response(body, status = 200) {
  return { ok: status < 400, status, headers: new Headers(), json: async () => body };
}
afterEach(() => vi.unstubAllGlobals());
it('preserves the edit-conflict discriminator without retrying a write', async () => {
  const fetch = vi.fn().mockResolvedValue(response({ error: { message: 'Reload the record.', kind: 'edit_conflict' } }, 409));
  vi.stubGlobal('fetch', fetch);
  await expect(request('products', { method: 'PUT', data: { ID: 7, version: 1 } }))
    .rejects.toMatchObject({ status: 409, kind: 'edit_conflict', message: 'Reload the record.' });
  expect(fetch).toHaveBeenCalledTimes(1);
});
it('sends real user id and cursor query parameters for reads and deletes', async () => {
  const fetch = vi.fn().mockResolvedValue(response({ data: [] }));
  vi.stubGlobal('fetch', fetch);
  await readSingleUser('token', 23);
  await readUsersPage('token', 20, 10, 'after');
  await deleteUser('token', 23);
  expect(fetch.mock.calls.map(([url]) => url)).toEqual([
    '/api/users?id=23', '/api/users?after_id=20&limit=10', '/api/users?id=23',
  ]);
  expect(fetch.mock.calls[2][1].method).toBe('DELETE');
});
it('does not retry a failed write and exposes the API error', async () => {
  const fetch = vi.fn().mockResolvedValue(response({ error: { message: 'Not enough stock.' } }, 409));
  vi.stubGlobal('fetch', fetch);
  await expect(createOrder('token', { items: [] })).rejects.toThrow('Not enough stock.');
  expect(fetch).toHaveBeenCalledTimes(1);
});
it('encodes literal list filters and leaves legacy cursor pagination separate', async () => {
  const fetch = vi.fn().mockResolvedValue(response({ data: [] }));
  vi.stubGlobal('fetch', fetch);
  await readUsersList('token', { offset: 50, limit: 51, q: ' 50%_! & Alex ', role: 'employee', sort: 'name', order: 'desc', owner_id: '' });
  const url = new URL(fetch.mock.calls[0][0], 'http://localhost');
  expect(Object.fromEntries(url.searchParams)).toEqual({ offset: '50', limit: '51', q: ' 50%_! & Alex ', role: 'employee', sort: 'name', order: 'desc' });
  expect(url.searchParams.has('after_id')).toBe(false);
});
