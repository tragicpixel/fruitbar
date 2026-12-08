import React, { useEffect, useMemo, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import useToken from '../App/useToken';
import { dateTime, positiveInteger } from '../../utils/format';
import Field, { useFieldErrors } from './Field';

const pageSizes = [20, 50, 100];
const defaultSortOptions = [{ value: 'id', label: 'ID' }];
const defaults = { q: '', role: '', owner_id: '', sort: 'id', order: 'asc', limit: '20' };

function validate(options, sortOptions) {
  const issues = {};
  if (!/^\d+$/.test(String(options.offset)) || !Number.isSafeInteger(Number(options.offset))) issues.offset = 'Page offset must be a non-negative integer.';
  if (!pageSizes.includes(Number(options.limit))) issues.limit = 'Choose a page size of 20, 50, or 100.';
  if (!sortOptions.some(option => option.value === options.sort)) issues.sort = 'Choose a valid sort field.';
  if (!['asc', 'desc'].includes(options.order)) issues.order = 'Choose ascending or descending order.';
  if (options.role && !['admin', 'employee', 'customer'].includes(options.role)) issues.role = 'Choose a valid user role.';
  if (options.owner_id && !positiveInteger(options.owner_id)) issues.owner_id = 'Owner ID must be a positive integer.';
  return issues;
}

function serialize(options) {
  const params = new URLSearchParams({ offset: String(options.offset), limit: String(options.limit), sort: options.sort, order: options.order });
  for (const key of ['q', 'role', 'owner_id']) {
    if (options[key]) params.set(key, options[key]);
  }
  return params;
}

export default function ResourceList({ title, singular, readList, columns, eyebrow, description, allowCreate = true, searchable = false, roleFilter = false, ownerFilter = false, sortOptions = defaultSortOptions }) {
  const { token } = useToken();
  const [params, setParams] = useSearchParams();
  const queryKey = params.toString();
  const applied = useMemo(() => {
    const query = new URLSearchParams(queryKey);
    return {
      offset: query.get('offset') || '0',
      limit: query.get('limit') || defaults.limit,
      sort: query.get('sort') || defaults.sort,
      order: query.get('order') || defaults.order,
      q: searchable ? query.get('q') || '' : '',
      role: roleFilter ? query.get('role') || '' : '',
      owner_id: ownerFilter ? query.get('owner_id') || '' : '',
    };
  }, [queryKey, searchable, roleFilter, ownerFilter]);
  const [draft, setDraft] = useState(applied);
  const [revision, setRevision] = useState(0);
  const [rows, setRows] = useState([]);
  const [total, setTotal] = useState(null);
  const [hasNext, setHasNext] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const validation = useFieldErrors(applied);
  const offset = Number(applied.offset);
  const limit = Number(applied.limit);

  useEffect(() => { setDraft(applied); }, [applied]);
  useEffect(() => {
    let active = true;
    const controller = new AbortController();
    setError(''); setLoading(true); setRows([]); setTotal(null); setHasNext(false);
    const issue = Object.values(validate(applied, sortOptions))[0];
    if (issue) {
      setError(issue); setLoading(false);
      return () => controller.abort();
    }
    // Lookahead keeps Next accurate even when a final page contains exactly the page size.
    readList(token, { ...applied, offset, limit: limit + 1 }, controller.signal).then(response => {
      if (!active) return;
      const data = response.data || [];
      setRows(data.slice(0, limit)); setHasNext(data.length > limit);
      const match = response.range?.match(/\/(\d+)$/);
      setTotal(match ? Number(match[1]) : null);
    }).catch(error => {
      if (active) setError(error.message || 'Could not load records.');
    }).finally(() => { if (active) setLoading(false); });
    return () => { active = false; controller.abort(); };
  }, [token, applied, offset, limit, revision, readList, sortOptions]);

  function change(event) {
    const { name, value } = event.target;
    setDraft(current => ({ ...current, [name]: value })); validation.clear(name);
  }
  function navigate(options) {
    const next = serialize(options);
    if (next.toString() === queryKey) setRevision(value => value + 1);
    else setParams(next);
  }
  function apply(event) {
    event.preventDefault();
    const options = { ...draft, offset: '0' };
    const issues = validate(options, sortOptions);
    // A partially typed number has an empty value but is not an empty filter.
    if (event.currentTarget.elements.namedItem('owner_id')?.validity.badInput) issues.owner_id = 'Owner ID must be a positive integer.';
    if (!validation.check(issues, event.currentTarget)) return;
    navigate(options);
  }
  function clear(event) {
    const owner = event.currentTarget.form.elements.namedItem('owner_id');
    // Incomplete numbers report an empty value, so React may skip the DOM reset.
    if (owner) owner.value = '';
    setDraft(defaults); validation.clearAll(); navigate({ ...defaults, offset: '0' });
  }
  const errorMessage = Object.values(validation.errors)[0] || error;
  const appliedIssues = validate(applied, sortOptions);
  const fieldError = name => validation.errors[name] || (draft[name] === applied[name] ? appliedIssues[name] : undefined);
  const displayedRange = rows.length ? `${offset + 1}–${offset + rows.length}` : '0';
  return <section className="list-card" aria-labelledby={`${singular}-list-title`}>
    <div className="section-heading">
      <div>
        {eyebrow && <p className="eyebrow">{eyebrow}</p>}
        <h2 id={`${singular}-list-title`}>{title}</h2>
        {description && <p>{description}</p>}
      </div>
      {allowCreate && <Link className="button button-primary" to={`/${singular}`}>Create {singular}</Link>}
    </div>
    <form className="list-toolbar" noValidate onSubmit={apply}>
      {searchable && <label className="search-field">Search {title.toLowerCase()}
        <input name="q" type="search" placeholder={`Search ${title.toLowerCase()} by name`} value={draft.q} onChange={change} />
      </label>}
      {roleFilter && <Field className="filter-field" id={`${singular}-filter-role`} label="Role" error={fieldError('role')}>
        <select name="role" value={draft.role} onChange={change}><option value="">All roles</option>
          {['customer', 'employee', 'admin'].map(role => <option key={role} value={role}>{role}</option>)}
        </select>
      </Field>}
      {ownerFilter && <Field className="filter-field" id={`${singular}-filter-owner`} label="Owner ID" error={fieldError('owner_id')}>
        <input name="owner_id" type="number" min="1" step="1" placeholder="All owners" value={draft.owner_id} onChange={change} />
      </Field>}
      <Field className="filter-field" id={`${singular}-filter-sort`} label="Sort by" error={fieldError('sort')}><select name="sort" value={draft.sort} onChange={change}>
        {sortOptions.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}
      </select></Field>
      <Field className="filter-field" id={`${singular}-filter-direction`} label="Sort direction" error={fieldError('order')}><select name="order" value={draft.order} onChange={change}>
        <option value="asc">Ascending</option><option value="desc">Descending</option>
      </select></Field>
      <Field className="filter-field" id={`${singular}-filter-limit`} label="Page size" error={fieldError('limit')}><select name="limit" value={draft.limit} onChange={change}>
        {pageSizes.map(size => <option key={size} value={size}>{size}</option>)}
      </select></Field>
      <div className="list-toolbar-actions">
        <button className="button button-primary" type="submit">Apply filters</button>
        <button className="button button-secondary" type="button" onClick={clear}>Clear filters</button>
        <button className="button button-secondary" type="button" disabled={loading} onClick={() => setRevision(value => value + 1)}>Refresh list</button>
      </div>
    </form>
    {errorMessage && <p className="error" role="alert">{errorMessage}</p>}
    {loading && <p className="status" role="status">Loading {title.toLowerCase()}…</p>}
    {!loading && !error && rows.length === 0 && <p className="empty-state">No {title.toLowerCase()} found.</p>}
    <div className="table-scroll" tabIndex="0" role="region" aria-label={`${title} table`}><table aria-label={`${title} list`}>
      <caption className="sr-only">{title}: record details and available actions</caption>
      <thead><tr><th scope="col">ID</th>{columns.map(column => <th scope="col" key={column.label}>{column.label}</th>)}<th scope="col">Last updated</th><th scope="col">Actions</th></tr></thead>
      <tbody>{rows.map(row => <tr key={row.ID}>
        <th scope="row">{row.ID}</th>{columns.map(column => <td key={column.label}>{column.render(row)}</td>)}
        <td>{dateTime(row.UpdatedAt)}</td><td><Link className="table-action" to={`/${singular}?id=${row.ID}`}>View / edit {singular} {row.ID}</Link></td>
      </tr>)}</tbody>
    </table></div>
    <div className="list-footer" role="group" aria-label="Pagination">
      <span aria-live="polite">{loading ? 'Loading…' : `Showing ${displayedRange}${total !== null ? ` of ${total}` : ''} ${title.toLowerCase()}`}</span>
      <div className="pagination-actions">
        <button className="button button-secondary" type="button" disabled={loading || !Number.isSafeInteger(offset) || offset <= 0} onClick={() => navigate({ ...applied, offset: 0 })}>First</button>
        <button className="button button-secondary" type="button" disabled={loading || !Number.isSafeInteger(offset) || offset <= 0} onClick={() => navigate({ ...applied, offset: Math.max(0, offset - limit) })}>Previous</button>
        <button className="button button-secondary" type="button" disabled={loading || !hasNext} onClick={() => navigate({ ...applied, offset: offset + limit })}>Next</button>
      </div>
    </div>
  </section>;
}
