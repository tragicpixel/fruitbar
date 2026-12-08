import React, { useState } from 'react';
import { Link } from 'react-router-dom';
import { resourceAPI } from '../../api/client';
import useRecordEditor from '../shared/useRecordEditor';
import EditorStatus from '../shared/EditorStatus';
const api = resourceAPI('users');
const empty = () => ({ name: '', role: 'customer', password: '', confirmation: '' });
const decode = user => ({ name: user.name, role: user.role, password: '', confirmation: '' });
export default function ViewEditUser() {
  const editor = useRecordEditor({ singular: 'user', api, empty, decode });
  const { id, form, setForm, busy, loaded, claims } = editor;
  const [showPassword, setShowPassword] = useState(false);
  const canEdit = claims.UserRole === 'admin';
  const change = event => setForm(value => ({ ...value, [event.target.name]: event.target.value }));
  function submit(event) {
    event.preventDefault();
    if (!form.name.trim()) { editor.setError('Enter a username.'); return; }
    if (!id && !form.password) { editor.setError('Enter a password.'); return; }
    if (form.password !== form.confirmation) { editor.setError('Passwords must match.'); return; }
    const user = { name: form.name.trim(), role: form.role };
    if (form.password) user.password = form.password;
    editor.save(user);
  }
  return <section>
    <Link to="/users">Back to users</Link><h2>{id ? 'View / edit user' : 'Create user'}</h2>
    <EditorStatus editor={editor} />
    {!canEdit && <p>Only administrators can change user accounts.</p>}
    <form onSubmit={submit}><fieldset disabled={busy || !loaded || !canEdit}>
      <label>Username<input name="name" autoComplete="off" required maxLength="100" value={form.name} onChange={change} /></label>
      <label>Role<select name="role" value={form.role} onChange={change}>
        {['customer', 'employee', 'admin'].map(role => <option key={role} value={role}>{role}</option>)}
      </select></label>
      {id && <p>Leave both password fields blank to keep the current password.</p>}
      <p className="muted">New passwords need at least 8 characters, a number, and a special character.</p>
      <label>Password<input name="password" type={showPassword ? 'text' : 'password'} autoComplete="new-password" minLength="8" required={!id} value={form.password} onChange={change} /></label>
      <label>Confirm password<input name="confirmation" type={showPassword ? 'text' : 'password'} autoComplete="new-password" required={!id || Boolean(form.password)} value={form.confirmation} onChange={change} /></label>
      <button type="button" aria-pressed={showPassword} onClick={() => setShowPassword(value => !value)}>{showPassword ? 'Hide passwords' : 'Show passwords'}</button>
      <div className="toolbar"><button type="submit">{id ? 'Update user' : 'Create user'}</button>
      <button type="button" onClick={editor.reset}>Reset changes</button>
      {id && Number(id) !== claims.UserID && <button type="button" className="danger" onClick={editor.remove}>Delete user</button>}</div>
    </fieldset></form>
  </section>;
}
