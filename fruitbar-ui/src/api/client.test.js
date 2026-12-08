import { afterEach, expect, it, vi } from 'vitest';
import { readSingleUser, readUsersPage, readUsersList, deleteUser } from './UserAPI';
import { createOrder } from './OrderAPI';
import { request, resourceAPI } from './client';
function response(body, status = 200) {
  return { ok: status < 400, status, headers: new Headers(), json: async () => body };
}
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });
it.each(['PUT', 'DELETE'])('preserves the edit-conflict discriminator without retrying %s', async method => {
  const fetch = vi.fn().mockResolvedValue(response({ error: { message: 'Reload the record.', kind: 'edit_conflict' } }, 409));
  vi.stubGlobal('fetch', fetch);
  await expect(request('products', { method, data: method === 'PUT' ? { ID: 7, version: 1 } : undefined, query: method === 'DELETE' ? { id: 7, version: 1 } : undefined }))
    .rejects.toMatchObject({ status: 409, kind: 'edit_conflict', message: 'Reload the record.' });
  expect(fetch).toHaveBeenCalledTimes(1);
});
it('sends real user id and cursor query parameters for reads and deletes', async () => {
  const fetch = vi.fn().mockResolvedValue(response({ data: [] }));
  vi.stubGlobal('fetch', fetch);
  await readSingleUser('token', 23);
  await readUsersPage('token', 20, 10, 'after');
  await deleteUser('token', 23, 4);
  expect(fetch.mock.calls.map(([url]) => url)).toEqual([
    '/api/users?id=23', '/api/users?after_id=20&limit=10', '/api/users?id=23&version=4',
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

it('sends the supplied idempotency key only on the opted-in create request', async () => {
  const fetch = vi.fn().mockResolvedValue(response({ data: [] }));
  vi.stubGlobal('fetch', fetch);
  await createOrder('token', { items: [] }, { idempotencyKey: '8fb0ab38-bd54-4c74-930b-215870a7b410' });
  await resourceAPI('products').create('token', { name: 'Apple' });
  expect(fetch.mock.calls[0][1].headers['Idempotency-Key']).toBe('8fb0ab38-bd54-4c74-930b-215870a7b410');
  expect(fetch.mock.calls[1][1].headers).not.toHaveProperty('Idempotency-Key');
});

it.each([
  [502, '<html>private gateway details</html>'],
  [503, ''],
  [500, '{broken json'],
])('turns an unreadable HTTP %s error into a safe service message without retrying', async (status, body) => {
  const fetch = vi.fn().mockResolvedValue({ ...response(null, status), json: async () => JSON.parse(body) });
  vi.stubGlobal('fetch', fetch);
  await expect(createOrder('token', { items: [] })).rejects.toMatchObject({
    status, message: `The service is temporarily unavailable (HTTP ${status}). Please try again.`,
  });
  expect(fetch).toHaveBeenCalledOnce();
});

it.each(['', '<html>not JSON</html>', '{broken', 'null', '[]', '42', '"text"'])('rejects an invalid successful response: %s', async body => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ...response(null, 201), json: async () => JSON.parse(body) }));
  await expect(createOrder('token', { items: [] })).rejects.toMatchObject({
    status: 201, kind: 'invalid_response', message: expect.stringContaining('check whether your changes were saved'),
  });
  expect(fetch).toHaveBeenCalledOnce();
});

it('preserves structured timeout and idempotency errors', async () => {
  const fetch = vi.fn()
    .mockResolvedValueOnce(response({ error: { message: 'Check whether the write saved.', kind: 'timeout' } }, 504))
    .mockResolvedValueOnce(response({ error: { message: 'The original order was deleted.', kind: 'idempotency_unavailable' } }, 409));
  vi.stubGlobal('fetch', fetch);
  await expect(createOrder('token', {})).rejects.toMatchObject({ status: 504, kind: 'timeout', message: 'Check whether the write saved.' });
  await expect(createOrder('token', {})).rejects.toMatchObject({ status: 409, kind: 'idempotency_unavailable', message: 'The original order was deleted.' });
  expect(fetch).toHaveBeenCalledTimes(2);
});

it('logs out for a non-JSON protected401 but not a failed login response', async () => {
  const dispatch = vi.spyOn(window, 'dispatchEvent');
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ...response(null, 401), json: async () => { throw new SyntaxError('private HTML'); } }));
  await expect(request('orders')).rejects.toMatchObject({ status: 401 });
  expect(dispatch).toHaveBeenCalledWith(expect.objectContaining({ type: 'fruitbar:unauthorized' }));
  dispatch.mockClear();
  await expect(request('users/login', { method: 'POST', data: {} })).rejects.toMatchObject({ status: 401 });
  expect(dispatch).not.toHaveBeenCalled();
});

it('accepts an empty204 response without attempting to parse it', async () => {
  const json = vi.fn();
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ...response(null, 204), json }));
  await expect(request('orders', { method: 'DELETE' })).resolves.toEqual({ range: null });
  expect(json).not.toHaveBeenCalled();
});

it('preserves caller cancellation during response parsing instead of reporting invalid JSON', async () => {
  const controller = new AbortController();
  const abort = new DOMException('Aborted', 'AbortError');
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ...response(null), json: async () => { controller.abort(); throw abort; } }));
  await expect(request('orders', { signal: controller.signal })).rejects.toBe(abort);
  expect(fetch).toHaveBeenCalledOnce();
});
