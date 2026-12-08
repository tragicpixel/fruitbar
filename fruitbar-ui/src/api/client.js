export async function request(resource, { token, method = 'GET', query, data, signal, idempotencyKey } = {}) {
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
        ...(idempotencyKey ? { 'Idempotency-Key': idempotencyKey } : {}),
      },
      ...(data !== undefined ? { body: JSON.stringify(data) } : {}),
      signal: controller.signal,
    });
    if (response.status === 401 && resource !== 'users/login') {
      window.dispatchEvent(new Event('fruitbar:unauthorized'));
    }
    let body;
    try {
      body = response.status === 204 ? {} : await response.json();
    } catch (error) {
      // A canceled body read is still cancellation, not a malformed response.
      if (error.name === 'AbortError') throw error;
    }
    const validBody = body !== null && typeof body === 'object' && !Array.isArray(body);
    if (!response.ok) {
      const apiError = validBody ? body.error : undefined;
      const fallback = response.status >= 500
        ? `The service is temporarily unavailable (HTTP ${response.status}). Please try again.`
        : `The request failed (HTTP ${response.status}). Please try again.`;
      const error = new Error(typeof apiError?.message === 'string' && apiError.message.trim() ? apiError.message : fallback);
      error.status = response.status;
      error.kind = typeof apiError?.kind === 'string' ? apiError.kind : undefined;
      throw error;
    }
    if (!validBody) {
      const error = new Error(`The service returned an invalid response (HTTP ${response.status}). Refresh to check whether your changes were saved.`);
      error.status = response.status;
      error.kind = 'invalid_response';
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
    create: (token, data, { idempotencyKey } = {}) => request(resource, { token, method: 'POST', data, idempotencyKey }),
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
    remove: (token, id, version) => request(resource, { token, method: 'DELETE', query: { id, version } }),
  };
}
