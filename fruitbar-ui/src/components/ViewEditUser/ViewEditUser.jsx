import React, { useState } from 'react';
import { Link } from 'react-router-dom';
import { resourceAPI } from '../../api/client';
import useRecordEditor from '../shared/useRecordEditor';
import EditorStatus from '../shared/EditorStatus';
import Field, { useFieldErrors, ValidationSummary } from '../shared/Field';
const api = resourceAPI('users');
const empty = () => ({ name: '', role: 'customer', password: '', confirmation: '' });
const decode = user => ({ name: user.name, role: user.role, password: '', confirmation: '' });
export default function ViewEditUser() {
  const editor = useRecordEditor({ singular: 'user', api, empty, decode });
  const { id, form, setForm, busy, loaded, claims } = editor;
  const [showPassword, setShowPassword] = useState(false);
  const validation = useFieldErrors(editor.record, id);
  const canEdit = claims.UserRole === 'admin';
  const change = event => {
    const { name, value } = event.target;
    validation.clear(name);
    if (name === 'password') validation.clear('confirmation');
    setForm(current => ({ ...current, [name]: value }));
  };
  function submit(event) {
    event.preventDefault();
    const issues = {};
    if (!form.name.trim()) issues.name = 'Enter a username.';
    else if (new TextEncoder().encode(form.name.trim()).length > 100) issues.name = 'Username must contain at most 100 UTF-8 bytes.';
    if (!['customer', 'employee', 'admin'].includes(form.role)) issues.role = 'Choose a valid role.';
    if (!id && !form.password) issues.password = 'Enter a password.';
    else if (form.password) {
      const bytes = new TextEncoder().encode(form.password).length;
      if (bytes < 8 || bytes > 72) issues.password = 'Password must contain 8–72 UTF-8 bytes.';
      else if (!/\p{Decimal_Number}/u.test(form.password)) issues.password = 'Password must contain a number.';
      else if (!Array.from(form.password).some(char => "!@#$%^&*()-_=[];',./?~`".includes(char))) issues.password = 'Password must contain a special character such as !, @, #, or ?.';
    }
    if (form.password !== form.confirmation) issues.confirmation = 'Passwords must match.';
    if (!validation.check(issues, event.currentTarget)) return;
    const user = { name: form.name.trim(), role: form.role };
    if (form.password) user.password = form.password;
    editor.save(user);
  }
  return <section>
    <Link className="back-link" to="/users">Back to users</Link><div className="editor-card">
    <div className="editor-heading"><span className="eyebrow">People &amp; access</span><h2>{id ? 'View / edit user' : 'Create user'}</h2><p>Keep account details and access levels up to date.</p></div>
    <EditorStatus editor={editor} />
    <ValidationSummary errors={validation.errors} />
    {!canEdit && <p>Only administrators can change user accounts.</p>}
    {id && <p className="field-help">Existing sessions must sign in again after a password or role change.</p>}
    <form noValidate onSubmit={submit}><fieldset disabled={busy || !loaded || !canEdit}>
      <div className="form-section"><h3>Account details</h3><div className="form-grid">
      <Field id="user-name" label="Username" error={validation.errors.name}><input name="name" autoComplete="off" required maxLength="100" value={form.name} onChange={change} /></Field>
      <Field id="user-role" label="Role" error={validation.errors.role}><select name="role" value={form.role} onChange={change}>
        {['customer', 'employee', 'admin'].map(role => <option key={role} value={role}>{role === 'admin' ? 'Administrator' : role.charAt(0).toUpperCase() + role.slice(1)}</option>)}
      </select></Field>
      </div></div><div className="form-section"><h3>Password</h3>
      {id && <p>Leave both password fields blank to keep the current password.</p>}
      <p id="password-help" className="password-help">Use 8–72 UTF-8 bytes, a number, and a special character such as !, @, #, or ?. Non-ASCII characters can use more than one byte.</p>
      <div className="form-grid"><Field id="user-password" label="Password" error={validation.errors.password}><input name="password" aria-describedby="password-help" type={showPassword ? 'text' : 'password'} autoComplete="new-password" required={!id} value={form.password} onChange={change} /></Field>
      <Field id="user-confirmation" label="Confirm password" error={validation.errors.confirmation}><input name="confirmation" type={showPassword ? 'text' : 'password'} autoComplete="new-password" required={!id || Boolean(form.password)} value={form.confirmation} onChange={change} /></Field></div>
      <button className="button-text password-toggle" type="button" aria-pressed={showPassword} onClick={() => setShowPassword(value => !value)}>{showPassword ? 'Hide passwords' : 'Show passwords'}</button></div>
      <div className="form-actions"><button className="button button-primary" type="submit" disabled={editor.conflict}>{id ? 'Update user' : 'Create user'}</button>
      <button type="button" onClick={() => { if (editor.reset()) validation.clearAll(); }}>Reset changes</button>
      {id && Number(id) !== claims.UserID && <button type="button" className="danger" disabled={editor.conflict} onClick={editor.remove}>Delete user</button>}</div>
    </fieldset></form>
  </div></section>;
}
