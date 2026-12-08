import React, { useState } from 'react';
import { request } from '../../api/client';
import Brand from '../shared/Brand';
import Field, { useFieldErrors, ValidationSummary } from '../shared/Field';
export default function Login({ setToken }) {
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const validation = useFieldErrors();
  async function submit(event) {
    event.preventDefault();
    const issues = {};
    if (!name.trim()) issues.name = 'Enter your username.';
    if (!password) issues.password = 'Enter your password.';
    if (!validation.check(issues, event.currentTarget)) return;
    setBusy(true); setError('');
    try {
      const response = await request('users/login', { method: 'POST', data: { name, password } });
      if (!response.token) throw new Error('The server did not return a session token.');
      setToken(response.token);
    } catch (error) { setError(error.message || 'Could not sign in. Please try again.'); }
    finally { setBusy(false); }
  }
  return <main className="login-wrapper"><div className="login-card">
    <h1><Brand /></h1><div className="login-heading"><span className="eyebrow">Welcome back</span><h2>Log in</h2><p className="muted">Your products, orders, and people. All in one place.</p></div>
    {error && <p className="error" role="alert">{error}</p>}
    <ValidationSummary errors={validation.errors} />
    <form noValidate onSubmit={submit}><fieldset disabled={busy}>
      <Field id="login-name" label="Username" error={validation.errors.name}><input name="name" autoComplete="username" required value={name} onChange={event => { setName(event.target.value); validation.clear('name'); }} /></Field>
      <Field id="login-password" label="Password" error={validation.errors.password}><input name="password" type="password" autoComplete="current-password" required value={password} onChange={event => { setPassword(event.target.value); validation.clear('password'); }} /></Field>
      <button className="button button-primary login-submit" type="submit">{busy ? 'Logging in…' : 'Log in'}</button>
    </fieldset></form>
  </div><p className="login-footnote">A fresh take on the everyday.</p></main>;
}
