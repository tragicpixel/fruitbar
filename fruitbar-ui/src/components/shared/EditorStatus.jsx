import React from 'react';
import { dateTime } from '../../utils/format';
export default function EditorStatus({ editor }) {
  return <>
    {editor.busy && <p role="status">Please wait…</p>}
    {editor.error && <p role="alert">{editor.error}</p>}
    {editor.message && <p role="status">{editor.message}</p>}
    {editor.record && <p className="muted">ID {editor.record.ID} · Created {dateTime(editor.record.CreatedAt)} · Updated {dateTime(editor.record.UpdatedAt)}</p>}
    {editor.id && !editor.loaded && !editor.busy && <button type="button" onClick={editor.reload}>Retry loading</button>}
  </>;
}
