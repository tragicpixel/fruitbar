import { useEffect, useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import useToken from '../App/useToken';
import { positiveInteger } from '../../utils/format';
import { useUnsavedChanges } from './UnsavedChanges';

const unchanged = form => form;

export default function useRecordEditor({ singular, api, empty, decode, extraDirty = false, normalizeForm = unchanged }) {
  const [params] = useSearchParams();
  const id = params.get('id');
  const navigate = useNavigate();
  const { token, claims } = useToken();
  const mounted = useRef(false);
  const context = `${token}:${id}`;
  const currentContext = useRef(context);
  currentContext.current = context;
  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);
  const [record, setRecord] = useState(null);
  const [form, setForm] = useState(() => empty(claims));
  const [busy, setBusy] = useState(Boolean(id));
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [conflict, setConflict] = useState(false);
  const [loaded, setLoaded] = useState(!id);
  const [revision, setRevision] = useState(0);
  const baseline = record ? decode(record) : empty(claims);
  const dirty = loaded && (extraDirty || JSON.stringify(normalizeForm(form)) !== JSON.stringify(normalizeForm(baseline)));
  const { confirmDiscard, markClean } = useUnsavedChanges(dirty);
  const userId = claims.UserID;
  useEffect(() => {
    let active = true;
    const controller = new AbortController();
    setError(''); setConflict(false); setRecord(null); setLoaded(!id); setForm(empty({ UserID: userId }));
    if (!id) { setBusy(false); return () => controller.abort(); }
    if (!positiveInteger(id)) { setError('The ID must be a positive integer.'); setBusy(false); return () => controller.abort(); }
    setBusy(true);
    api.read(token, id, controller.signal).then(response => {
      if (!active) return;
      const item = response.data?.[0];
      if (!item || Number(item.ID) !== Number(id)) throw new Error(`The requested ${singular} was not returned.`);
      setRecord(item); setForm(decode(item)); setLoaded(true);
    }).catch(error => { if (active) setError(error.message); })
      .finally(() => { if (active) setBusy(false); });
    return () => { active = false; controller.abort(); };
  }, [id, token, singular, api, empty, decode, userId, revision]);
  async function save(data) {
    if (busy || conflict || !loaded) return;
    if (id && (!Number.isSafeInteger(record?.version) || record.version < 1)) {
      setError('The record has no usable version. Reload before saving.');
      setConflict(true);
      return;
    }
    setBusy(true); setError(''); setMessage('');
    try {
      const response = id ? await api.update(token, { ...data, ID: Number(id), version: record.version }) : await api.create(token, data);
      if (!mounted.current || currentContext.current !== context) return;
      const item = response.data?.[0];
      if (!item?.ID) throw new Error('The server did not return the saved record. Refresh before trying again.');
      setRecord(item); setForm(decode(item)); setLoaded(true);
      setMessage(`Successfully ${id ? 'updated' : 'created'} ${singular} ${item.ID}.`);
      markClean();
      if (!id) navigate(`/${singular}?id=${item.ID}`, { replace: true });
      return item;
    } catch (error) {
      if (mounted.current && currentContext.current === context) {
        setError(error.message || `Could not save ${singular}.`);
        if (error.status === 409 && error.kind === 'edit_conflict') setConflict(true);
      }
    } finally {
      if (mounted.current && currentContext.current === context) setBusy(false);
    }
  }
  async function remove() {
    if (busy || conflict || !loaded) return;
    if (!window.confirm(`Delete ${singular} ${id}? This cannot be undone.`)) return;
    setBusy(true); setError(''); setMessage('');
    try {
      await api.remove(token, id);
      if (mounted.current && currentContext.current === context) {
        markClean();
        navigate(`/${singular}s`);
      }
    } catch (error) {
      if (mounted.current && currentContext.current === context) setError(error.message || `Could not delete ${singular}.`);
    } finally {
      if (mounted.current && currentContext.current === context) setBusy(false);
    }
  }
  return { id, token, claims, record, form, setForm, busy, error, setError, message, loaded, conflict, dirty, save, remove,
    reset: () => {
      if (!confirmDiscard('Reset changes? Your unsaved changes will be discarded.')) return false;
      markClean();
      setForm(record ? decode(record) : empty(claims)); setError(''); setMessage('');
      return true;
    },
    reload: () => {
      if (!confirmDiscard('Reload the latest saved record? Your unsaved changes will be discarded.')) return false;
      markClean();
      setMessage('');
      setRevision(value => value + 1);
      return true;
    },
  };
}
