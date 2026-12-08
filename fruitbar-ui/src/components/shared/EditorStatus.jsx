import React from 'react';
import { dateTime } from '../../utils/format';
export default function EditorStatus({ editor }) {
  return <>
    {editor.busy && <p className="status" role="status">Please wait…</p>}
    {editor.error && <p className="error" role="alert">{editor.error}</p>}
    {editor.message && <p className="status" role="status">{editor.message}</p>}
    {editor.record && <div className="record-meta"><span className="record-id">Record #{editor.record.ID}</span><span>Created {dateTime(editor.record.CreatedAt)}</span><span>Updated {dateTime(editor.record.UpdatedAt)}</span></div>}
    {editor.id && !editor.loaded && !editor.busy && <button className="button button-secondary" type="button" onClick={editor.reload}>Retry loading</button>}
  </>;
}
