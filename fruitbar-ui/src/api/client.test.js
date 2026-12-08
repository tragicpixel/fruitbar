import { afterEach, expect, it, vi } from 'vitest';
import { readSingleUser, readUsersPage, deleteUser } from './UserAPI';
import { createOrder } from './OrderAPI';
function response(body, status = 200) {
  return { ok: status < 400, status, headers: new Headers(), json: async () => body };
}
afterEach(() => vi.unstubAllGlobals());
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
