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
    <Link className="back-link" to="/users">Back to users</Link><div className="editor-card">
    <div className="editor-heading"><span className="eyebrow">People &amp; access</span><h2>{id ? 'View / edit user' : 'Create user'}</h2><p>Keep account details and access levels up to date.</p></div>
    <EditorStatus editor={editor} />
    {!canEdit && <p>Only administrators can change user accounts.</p>}
    <form onSubmit={submit}><fieldset disabled={busy || !loaded || !canEdit}>
      <div className="form-section"><h3>Account details</h3><div className="form-grid">
      <label>Username<input name="name" autoComplete="off" required maxLength="100" value={form.name} onChange={change} /></label>
      <label>Role<select name="role" value={form.role} onChange={change}>
        {['customer', 'employee', 'admin'].map(role => <option key={role} value={role}>{role === 'admin' ? 'Administrator' : role.charAt(0).toUpperCase() + role.slice(1)}</option>)}
      </select></label>
      </div></div><div className="form-section"><h3>Password</h3>
      {id && <p>Leave both password fields blank to keep the current password.</p>}
      <p id="password-help" className="password-help">Use 8–72 UTF-8 bytes, a number, and a special character such as !, @, #, or ?. Non-ASCII characters can use more than one byte.</p>
      <div className="form-grid"><label>Password<input name="password" aria-describedby="password-help" type={showPassword ? 'text' : 'password'} autoComplete="new-password" required={!id} value={form.password} onChange={change} /></label>
      <label>Confirm password<input name="confirmation" type={showPassword ? 'text' : 'password'} autoComplete="new-password" required={!id || Boolean(form.password)} value={form.confirmation} onChange={change} /></label></div>
      <button className="button-text password-toggle" type="button" aria-pressed={showPassword} onClick={() => setShowPassword(value => !value)}>{showPassword ? 'Hide passwords' : 'Show passwords'}</button></div>
      <div className="form-actions"><button className="button button-primary" type="submit">{id ? 'Update user' : 'Create user'}</button>
      <button type="button" onClick={editor.reset}>Reset changes</button>
      {id && Number(id) !== claims.UserID && <button type="button" className="danger" onClick={editor.remove}>Delete user</button>}</div>
    </fieldset></form>
  </div></section>;
}
