import { randomUUID } from 'node:crypto';
import { test as base, expect } from '@playwright/test';

const validID = id => Number.isSafeInteger(id) && id > 0;

// A fixture gives cleanup its own timeout, including when the browser journey fails.
export const test = base.extend({
  records: [async ({ page, request, baseURL }, use) => {
    const records = { name: `browser-${randomUUID()}`, products: new Set(), orders: new Set(), users: new Set() };
    const pending = [];
    const failures = [];
    const creations = [];
    let token;
    let acceptingResponses = true;

    function belongsToRun(resource, record, input) {
      return resource === 'products' || resource === 'users'
        ? record?.name === records.name
        : record?.ownerid === input.ownerid && record.items?.length === 1
          && record.items[0].productid === input.items[0].productid
          && records.products.has(record.items[0].productid);
    }

    async function capture(browserRequest) {
      const url = new URL(browserRequest.url());
      if (url.origin !== new URL(baseURL).origin || browserRequest.method() !== 'POST') return;
      if (!['/api/users/login', '/api/users', '/api/products', '/api/orders'].includes(url.pathname)) return;
      const input = browserRequest.postDataJSON();
      if (['/api/products', '/api/users'].includes(url.pathname) && input.name !== records.name) return;
      if (url.pathname === '/api/orders' && (!validID(input.ownerid) || input.items?.length !== 1 || !records.products.has(input.items[0].productid))) return;
      const resource = url.pathname.split('/').pop();
      // The server can commit even if the browser never receives a usable response.
      // Save the intent first; teardown can recover its ID from the real API.
      const creation = resource === 'login' ? null : { resource, input, id: null };
      if (creation) creations.push(creation);
      try {
        const response = await browserRequest.response();
        if (!response || !response.ok()) return;
        const body = await response.json();
        if (!acceptingResponses) return;
        if (resource === 'login') {
          // Keep the initial cleanup session when a journey switches roles later.
          // Mutating journeys start as admin so product teardown stays authorized.
          if (!token && typeof body.token === 'string' && body.token) token = body.token;
          return;
        }
        const record = body.data?.[0];
        if (response.status() === 201 && validID(record?.ID) && belongsToRun(resource, record, input)) {
          creation.id = record.ID;
          records[resource].add(record.ID);
        }
      } catch {
        // An aborted request or unreadable body leaves this creation unresolved.
      }
    }
    // Start tracking when a write is sent, so an assertion failure before its response
    // cannot skip the newly created record during cleanup. Never persist auth data.
    const track = browserRequest => pending.push(capture(browserRequest).catch(() => {
      failures.push('Could not track a creation response for cleanup');
    }));
    async function settleWrites() {
      let timer;
      try {
        await Promise.race([
          Promise.all(pending),
          new Promise((_, reject) => { timer = setTimeout(() => reject(new Error('Timed out waiting for creation responses')), 12_000); }),
        ]);
      } finally {
        clearTimeout(timer);
      }
    }
    records.waitForWrites = async () => {
      await settleWrites();
      if (failures.length) throw new Error(failures.join('; '));
    };

    function options(deadline) {
      if (!token) throw new Error('No cleanup session');
      const remaining = deadline - Date.now();
      if (remaining <= 0) throw new Error('Cleanup deadline exceeded');
      return { headers: { Authorization: `Bearer ${token}` }, timeout: Math.min(5_000, remaining) };
    }

    async function recover(creation, deadline) {
      const { resource, input } = creation;
      const filter = resource === 'orders' ? { owner_id: input.ownerid } : { q: records.name };
      let afterID = 0;
      let found = false;
      // Discover before deleting. ID cursors keep later pages stable; a cap or
      // timeout is an error, never evidence that the missing record was absent.
      for (let page = 0; page < 100; page++) {
        const params = new URLSearchParams({ ...filter, after_id: afterID, limit: 100, sort: 'id', order: 'asc' });
        const response = await request.get(`/api/${resource}?${params}`, options(deadline));
        if (response.status() !== 200) throw new Error('Recovery lookup failed');
        const rows = (await response.json()).data;
        if (!Array.isArray(rows)) throw new Error('Recovery lookup returned no records');
        for (const record of rows) {
          if (!validID(record?.ID) || record.ID <= afterID) throw new Error('Recovery cursor did not advance');
          afterID = record.ID;
          if (!belongsToRun(resource, record, input)) continue;
          const matchesInput = resource === 'products'
            ? record.price === input.price && record.numInStock === input.numInStock && record.symbol === (input.symbol || '')
            : resource === 'users' ? record.role === input.role
              : record.items[0].quantity === input.items[0].quantity;
          if (!matchesInput) continue;
          records[resource].add(record.ID);
          found = true;
        }
        if (rows.length < 100) {
          if (!found) throw new Error('Creation outcome is still unknown');
          return;
        }
      }
      throw new Error('Recovery page limit exceeded');
    }

    page.on('request', track);
    try {
      await use(records);
    } finally {
      page.off('request', track);
      try {
        await settleWrites();
      } catch {
        failures.push('Timed out waiting for creation responses; attempted API recovery');
      }
      acceptingResponses = false;
      const recoveryDeadline = Date.now() + 10_000;
      for (const creation of creations.filter(creation => creation.id === null)) {
        try {
          await recover(creation, recoveryDeadline);
        } catch {
          failures.push(`Could not resolve this run's ${creation.resource} creation with no confirmed response`);
        }
      }
      // Reserve time for deletion even when discovery fails. Orders must go first
      // because their items protect referenced products from deletion.
      const deletionDeadline = Date.now() + 20_000;
      for (const resource of ['orders', 'products', 'users']) {
        for (const id of records[resource]) {
          try {
            const existing = await request.get(`/api/${resource}?id=${id}`, options(deletionDeadline));
            if (existing.status() === 404) continue;
            if (existing.status() !== 200) throw new Error('Could not verify record ownership');
            const record = (await existing.json()).data?.[0];
            if (record?.ID !== id || !creations.some(creation => creation.resource === resource && belongsToRun(resource, record, creation.input))) {
              throw new Error('Refused to delete a record that does not belong to this run');
            }
            if (!validID(record.version)) throw new Error('Cleanup record has no usable version');
            const deleted = await request.delete(`/api/${resource}?id=${id}&version=${record.version}`, options(deletionDeadline));
            if (![200, 404].includes(deleted.status())) throw new Error('Deletion failed');
            const absent = await request.get(`/api/${resource}?id=${id}`, options(deletionDeadline));
            if (absent.status() !== 404) throw new Error('Record still exists');
          } catch {
            failures.push(`Could not confirm cleanup of this run's ${resource} ID ${id}`);
          }
        }
      }
      if (failures.length) throw new Error(failures.join('; '));
    }
  }, { timeout: 60_000 }],
});

export { expect };
