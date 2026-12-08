export async function request(resource, { token, method = 'GET', query, data, signal } = {}) {
  const params = new URLSearchParams(query);
  const url = `/api/${resource}${params.size ? `?${params}` : ''}`;
  const controller = new AbortController();
  const abort = () => controller.abort();
  if (signal?.aborted) abort();
  signal?.addEventListener('abort', abort, { once: true });
  const timeout = setTimeout(abort, 10000);
  try {
    const response = await fetch(url, {
      method,
      headers: {
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
        ...(data !== undefined ? { 'Content-Type': 'application/json' } : {}),
      },
      ...(data !== undefined ? { body: JSON.stringify(data) } : {}),
      signal: controller.signal,
    });
    const body = response.status === 204 ? {} : await response.json();
    if (!response.ok) {
      if (response.status === 401 && resource !== 'users/login') {
        window.dispatchEvent(new Event('fruitbar:unauthorized'));
      }
      const error = new Error(body.error?.message || `Request failed (${response.status}).`);
      error.status = response.status;
      error.kind = body.error?.kind;
      throw error;
    }
    return { ...body, range: response.headers.get('Content-Range') };
  } catch (error) {
    if (error.name === 'AbortError' && !signal?.aborted) {
      throw new Error('The request timed out. Refresh to check whether your changes were saved.');
    }
    throw error;
  } finally {
    clearTimeout(timeout);
    signal?.removeEventListener('abort', abort);
  }
}

export function resourceAPI(resource) {
  return {
    create: (token, data) => request(resource, { token, method: 'POST', data }),
    read: (token, id, signal) => request(resource, { token, query: { id }, signal }),
    page: (token, startId, limit, direction = 'after', signal) => request(resource, {
      token, query: { [direction === 'before' ? 'before_id' : 'after_id']: startId, limit }, signal,
    }),
    list: (token, options = {}, signal) => request(resource, {
      token,
      query: Object.fromEntries(Object.entries({ offset: 0, limit: 20, ...options })
        .filter(([, value]) => value !== undefined && value !== null && value !== '')),
      signal,
    }),
    update: (token, data) => request(resource, { token, method: 'PUT', data }),
    remove: (token, id) => request(resource, { token, method: 'DELETE', query: { id } }),
  };
}
