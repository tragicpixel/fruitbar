import React, { useState } from 'react';
import { request } from '../../api/client';
import './Login.css';
export default function Login({ setToken }) {
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  async function submit(event) {
    event.preventDefault(); setBusy(true); setError('');
    try {
      const response = await request('users/login', { method: 'POST', data: { name, password } });
      if (!response.token) throw new Error('The server did not return a session token.');
      setToken(response.token);
    } catch (error) { setError(error.message || 'Could not sign in. Please try again.'); }
    finally { setBusy(false); }
  }
  return <main className="login-wrapper">
    <h1>Fruitbar</h1><h2>Log in</h2><p>A simple fruit inventory and order manager.</p>
    {error && <p role="alert">{error}</p>}
    <form onSubmit={submit}><fieldset disabled={busy}>
      <label>Username<input autoComplete="username" required value={name} onChange={event => setName(event.target.value)} /></label>
      <label>Password<input type="password" autoComplete="current-password" required value={password} onChange={event => setPassword(event.target.value)} /></label>
      <button type="submit">{busy ? 'Logging in…' : 'Log in'}</button>
    </fieldset></form>
  </main>;
}
