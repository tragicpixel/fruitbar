import React, { useEffect, useState } from 'react';
import { readAccounts } from '../../api/UserAPI';
import { positiveInteger } from '../../utils/format';
import Field from './Field';

const pageSize = 50;

export default function AccountPicker({ token, value, onChange, readOnly = false, error, id = 'order-owner', name = 'ownerid', required = true, emptyLabel = 'Choose an account' }) {
  const [accounts, setAccounts] = useState([]);
  const [selected, setSelected] = useState(null);
  const [search, setSearch] = useState('');
  const [query, setQuery] = useState({ q: '', offset: 0 });
  const [loading, setLoading] = useState(!readOnly);
  const [loadError, setLoadError] = useState('');
  const [selectedError, setSelectedError] = useState('');
  const [total, setTotal] = useState(null);
  const [revision, setRevision] = useState(0);

  useEffect(() => {
    if (readOnly) return;
    let active = true;
    const controller = new AbortController();
    setLoading(true);
    setLoadError('');
    readAccounts(token, { ...query, limit: pageSize }, controller.signal)
      .then(response => {
        if (!active) return;
        if (!Array.isArray(response.data)) throw new Error('Could not load accounts.');
        setAccounts(response.data);
        const count = Number(response.range?.split('/')[1]);
        setTotal(Number.isSafeInteger(count) && count >= 0 ? count : null);
      })
      .catch(error => { if (active) setLoadError(error.message); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; controller.abort(); };
  }, [token, readOnly, query, revision]);

  // Resolve the saved owner separately so filtering and pagination never replace it.
  useEffect(() => {
    let active = true;
    const controller = new AbortController();
    setSelectedError('');
    if (!positiveInteger(value)) { setSelected(null); return () => controller.abort(); }
    readAccounts(token, { id: value }, controller.signal)
      .then(response => {
        if (!active) return;
        const account = response.data?.[0];
        if (!account || String(account.ID) !== String(value)) throw new Error('The selected account is unavailable.');
        setSelected(account);
      })
      .catch(error => { if (active) setSelectedError(error.message); });
    return () => { active = false; controller.abort(); };
  }, [token, value, revision]);

  const current = String(selected?.ID) === String(value) ? selected : null;
  const options = readOnly ? [] : accounts;
  const selectedOutsidePage = current && !options.some(account => String(account.ID) === String(value));
  const unresolved = value && !current && !options.some(account => String(account.ID) === String(value));
  const hasNext = total === null ? accounts.length === pageSize : query.offset + pageSize < total;

  function findAccounts() {
    setQuery({ q: search.trim(), offset: 0 });
  }

  return <div className="account-picker">
    <Field id={id} label="Account" error={error}>
      <select name={name} required={required} value={value} disabled={readOnly || loading} onChange={event => {
        const id = event.target.value;
        setSelected(accounts.find(account => String(account.ID) === id) || null);
        onChange(id);
      }}>
        <option value="">{emptyLabel}</option>
        {unresolved && <option value={value}>{selectedError || !positiveInteger(value) ? 'Account unavailable' : 'Loading account…'}</option>}
        {selectedOutsidePage && <option value={current.ID}>{current.name}</option>}
        {options.map(account => <option key={account.ID} value={account.ID}>{account.name}</option>)}
      </select>
    </Field>
    {readOnly && <p className="field-help">Orders are assigned to your account.</p>}
    {!readOnly && <>
      <div className="account-search">
        <label htmlFor={`${id}-search`}>Search accounts</label>
        <div className="account-search-controls">
          <input id={`${id}-search`} type="search" value={search} placeholder="Search by name" onChange={event => setSearch(event.target.value)} onKeyDown={event => {
            if (event.key === 'Enter') { event.preventDefault(); findAccounts(); }
          }} />
          <button type="button" onClick={findAccounts}>Find accounts</button>
        </div>
      </div>
      {loading && <p className="field-help" role="status">Loading accounts…</p>}
      {!loading && !loadError && accounts.length === 0 && <p className="field-help" role="status">No accounts match this search.</p>}
      {!loading && !loadError && (query.offset > 0 || hasNext) && <div className="account-pages" aria-label="Account search pages">
        <button type="button" disabled={query.offset === 0} onClick={() => setQuery(value => ({ ...value, offset: Math.max(0, value.offset - pageSize) }))}>Previous accounts</button>
        <button type="button" disabled={!hasNext} onClick={() => setQuery(value => ({ ...value, offset: value.offset + pageSize }))}>Next accounts</button>
      </div>}
    </>}
    {(loadError || selectedError) && <p className="field-error" role="alert">
      {selectedError ? 'Could not load the selected account.' : 'Could not load accounts.'}{' '}
      <button type="button" onClick={() => setRevision(value => value + 1)}>Retry accounts</button>
    </p>}
  </div>;
}
