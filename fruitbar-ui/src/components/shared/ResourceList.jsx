import React, { useEffect, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import useToken from '../App/useToken';
import { dateTime } from '../../utils/format';

export default function ResourceList({ title, singular, readPage, columns, allowCreate = true }) {
  const { token } = useToken();
  const [params, setParams] = useSearchParams();
  const initialCursor = params.get('start_id') || '0';
  const cursor = Number(initialCursor);
  const setCursor = value => setParams(value === 0 ? {} : { start_id: String(value) });
  const [history, setHistory] = useState({});
  const [limit, setLimit] = useState(20);
  const [draftLimit, setDraftLimit] = useState('20');
  const [revision, setRevision] = useState(0);
  const [rows, setRows] = useState([]);
  const [total, setTotal] = useState(null);
  const [hasNext, setHasNext] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  useEffect(() => {
    let active = true;
    const controller = new AbortController();
    setError(''); setLoading(true); setRows([]); setHasNext(false);
    if (!/^\d+$/.test(initialCursor) || !Number.isSafeInteger(cursor) || cursor < 0) {
      setError('The starting ID must be a non-negative integer.'); setLoading(false);
      return () => controller.abort();
    }
    // One extra record determines Next accurately without guessing from ID gaps or totals.
    readPage(token, cursor, limit + 1, 'after', controller.signal).then(response => {
      if (!active) return;
      const data = response.data || [];
      setRows(data.slice(0, limit)); setHasNext(data.length > limit);
      const match = response.range?.match(/\/(\d+)$/);
      setTotal(match ? Number(match[1]) : null);
    }).catch(error => {
      if (active) setError(error.message || 'Could not load records.');
    }).finally(() => { if (active) setLoading(false); });
    return () => { active = false; controller.abort(); };
  }, [token, cursor, limit, revision, readPage, initialCursor]);
  function refresh(event) {
    event.preventDefault();
    const size = Number(draftLimit);
    if (!Number.isInteger(size) || size < 1 || size > 100) {
      setError('Page size must be an integer from 1 to 100.'); return;
    }
    if (size !== limit) { setLimit(size); setCursor(0); setHistory({}); }
    setRevision(value => value + 1);
  }
  function next() {
    const nextCursor = rows[rows.length - 1].ID;
    setHistory(value => ({ ...value, [nextCursor]: cursor })); setCursor(nextCursor);
  }
  function previous() {
    setCursor(history[cursor] || 0);
  }
  return <section>
    <div className="section-heading"><h2>{title}</h2>{allowCreate && <Link to={`/${singular}`}>Create {singular}</Link>}</div>
    <form className="toolbar" onSubmit={refresh}>
      <label>Page size<input type="number" min="1" max="100" step="1" value={draftLimit} onChange={event => setDraftLimit(event.target.value)} /></label>
      <button disabled={loading}>Refresh list</button>
    </form>
    {error && <p role="alert">{error}</p>}
    {loading && <p role="status">Loading {title.toLowerCase()}…</p>}
    {!loading && !error && rows.length === 0 && <p>No {title.toLowerCase()} found.</p>}
    <div className="table-scroll"><table>
      <thead><tr><th>ID</th>{columns.map(column => <th key={column.label}>{column.label}</th>)}<th>Last updated</th><th>Actions</th></tr></thead>
      <tbody>{rows.map(row => <tr key={row.ID}>
        <td>{row.ID}</td>{columns.map(column => <td key={column.label}>{column.render(row)}</td>)}
        <td>{dateTime(row.UpdatedAt)}</td><td><Link to={`/${singular}?id=${row.ID}`}>View / edit {singular} {row.ID}</Link></td>
      </tr>)}</tbody>
    </table></div>
    <div className="toolbar" aria-label="Pagination">
      <button type="button" disabled={loading || cursor === 0} onClick={() => { setCursor(0); setHistory({}); }}>First</button>
      <button type="button" disabled={loading || cursor === 0} onClick={previous}>Previous</button>
      <span>{rows.length} displayed{total !== null ? ` · ${total} total` : ''}</span>
      <button type="button" disabled={loading || !hasNext} onClick={next}>Next</button>
    </div>
  </section>;
}
