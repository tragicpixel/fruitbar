import { useEffect, useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import useToken from '../App/useToken';
import { positiveInteger } from '../../utils/format';
import { useUnsavedChanges } from './UnsavedChanges';

const unchanged = form => form;
const pendingCreateWarning = 'An order may already exist. Leaving or reloading loses this safe retry. Check the orders list before creating another to avoid duplicates.';
const definiteRejection = error => [400, 401, 403, 404, 405, 409, 413, 415, 422, 429].includes(error.status)
  && !['idempotency_conflict', 'idempotency_unavailable'].includes(error.kind);

export default function useRecordEditor({ singular, api, empty, decode, extraDirty = false, normalizeForm = unchanged, idempotentCreate = false }) {
  const [params] = useSearchParams();
  const id = params.get('id');
  const navigate = useNavigate();
  const { token, claims } = useToken();
  const mounted = useRef(false);
  const writeInFlight = useRef(false);
  const createAttempt = useRef(null);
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
  const [pendingCreate, setPendingCreate] = useState(null);
  const baseline = record ? decode(record) : empty(claims);
  const dirty = loaded && (Boolean(pendingCreate) || extraDirty || JSON.stringify(normalizeForm(form)) !== JSON.stringify(normalizeForm(baseline)));
  const { confirmDiscard, markClean } = useUnsavedChanges(dirty, pendingCreate ? pendingCreateWarning : '');
  const userId = claims.UserID;
  useEffect(() => {
    let active = true;
    const controller = new AbortController();
    writeInFlight.current = false;
    createAttempt.current = null;
    setPendingCreate(null);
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
  async function save(data, retryOriginal = false) {
    if (writeInFlight.current || busy || conflict || !loaded) return;
    if (!id && idempotentCreate && createAttempt.current?.context === context && !retryOriginal) {
      setError('Use Retry original order to check the pending save before changing or creating another order.');
      return;
    }
    if (id && (!Number.isSafeInteger(record?.version) || record.version < 1)) {
      setError('The record has no usable version. Reload before saving.');
      setConflict(true);
      return;
    }
    writeInFlight.current = true;
    setBusy(true); setError(''); setMessage('');
    let attempt;
    try {
      if (!id && idempotentCreate) {
        attempt = createAttempt.current?.context === context ? createAttempt.current : {
          context, key: crypto.randomUUID(), data: structuredClone(data), uncertain: false,
        };
        createAttempt.current = attempt;
        setPendingCreate(attempt);
      }
      const response = id
        ? await api.update(token, { ...data, ID: Number(id), version: record.version })
        : attempt ? await api.create(token, attempt.data, { idempotencyKey: attempt.key }) : await api.create(token, data);
      if (!mounted.current || currentContext.current !== context) return;
      const item = Array.isArray(response.data) && response.data.length === 1 ? response.data[0] : null;
      if (!Number.isSafeInteger(item?.ID) || item.ID < 1 || !Number.isSafeInteger(item.version) || item.version < 1) {
        throw Object.assign(new Error('The server did not return the saved record. Refresh to check whether your changes were saved.'), { kind: 'invalid_response' });
      }
      const savedForm = decode(item);
      createAttempt.current = null;
      setPendingCreate(null);
      setRecord(item); setForm(savedForm); setLoaded(true);
      setMessage(retryOriginal ? `Recovered ${singular} ${item.ID}. Review its current saved details before editing.` : `Successfully ${id ? 'updated' : 'created'} ${singular} ${item.ID}.`);
      markClean();
      if (!id) navigate(`/${singular}?id=${item.ID}`, { replace: true });
      return item;
    } catch (error) {
      if (mounted.current && currentContext.current === context) {
        if (attempt) {
          if (!attempt.uncertain && definiteRejection(error)) {
            createAttempt.current = null;
            setPendingCreate(null);
          } else {
            attempt.uncertain = true;
            setPendingCreate(attempt);
          }
        }
        setError(attempt && error.kind === 'invalid_response'
          ? 'The service did not confirm whether the order was saved. Retry the original order to check.'
          : error.message || `Could not save ${singular}.`);
        if (error.status === 409 && error.kind === 'edit_conflict') setConflict(true);
      }
    } finally {
      if (mounted.current && currentContext.current === context) {
        writeInFlight.current = false;
        setBusy(false);
      }
    }
  }
  async function remove() {
    if (writeInFlight.current || busy || conflict || !loaded || !id) return;
    if (!Number.isSafeInteger(record?.version) || record.version < 1) {
      setError('The record has no usable version. Reload before deleting.');
      setConflict(true);
      return;
    }
    if (!window.confirm(`Delete ${singular} ${id}? This cannot be undone.`)) return;
    writeInFlight.current = true;
    setBusy(true); setError(''); setMessage('');
    try {
      await api.remove(token, id, record.version);
      if (mounted.current && currentContext.current === context) {
        markClean();
        navigate(`/${singular}s`);
      }
    } catch (error) {
      if (mounted.current && currentContext.current === context) {
        setError(error.message || `Could not delete ${singular}.`);
        if (error.status === 409 && error.kind === 'edit_conflict') setConflict(true);
      }
    } finally {
      if (mounted.current && currentContext.current === context) {
        writeInFlight.current = false;
        setBusy(false);
      }
    }
  }
  return { id, token, claims, record, form, setForm, busy, error, setError, message, loaded, conflict, dirty, pendingCreate, save, remove,
    retryCreate: () => {
      const attempt = createAttempt.current;
      if (!attempt || attempt.context !== context || id) return;
      return save(attempt.data, true);
    },
    reset: () => {
      if (writeInFlight.current || busy) return false;
      const prompt = pendingCreate
        ? 'Discard this pending order request? This does not delete an order that was saved. Check the orders list before creating another; it could create a duplicate.'
        : 'Reset changes? Your unsaved changes will be discarded.';
      if (!confirmDiscard(prompt)) return false;
      createAttempt.current = null;
      setPendingCreate(null);
      markClean();
      setForm(record ? decode(record) : empty(claims)); setError(''); setMessage('');
      return true;
    },
    reload: () => {
      if (writeInFlight.current || busy) return false;
      if (!confirmDiscard('Reload the latest saved record? Your unsaved changes will be discarded.')) return false;
      createAttempt.current = null;
      setPendingCreate(null);
      markClean();
      setMessage('');
      setRevision(value => value + 1);
      return true;
    },
  };
}
