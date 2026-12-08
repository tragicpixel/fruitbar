import React, { createContext, useCallback, useContext, useEffect, useState } from 'react';
const AuthContext = createContext(null);
export function tokenClaims(token) {
  try {
    const payload = token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/');
    const bytes = Uint8Array.from(atob(payload), character => character.charCodeAt(0));
    return JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(bytes));
  } catch { return {}; }
}
function storedToken() {
  try {
    const token = JSON.parse(localStorage.getItem('token'));
    if (typeof token !== 'string') return null;
    const { exp } = tokenClaims(token);
    return exp && exp * 1000 <= Date.now() ? null : token;
  } catch { return null; }
}
export function AuthProvider({ children }) {
  const [token, updateToken] = useState(storedToken);
  const setToken = useCallback(value => {
    if (value) localStorage.setItem('token', JSON.stringify(value));
    else localStorage.removeItem('token');
    updateToken(value || null);
  }, []);
  useEffect(() => {
    const logout = () => setToken(null);
    const sync = event => { if (event.key === 'token') updateToken(storedToken()); };
    window.addEventListener('fruitbar:unauthorized', logout);
    window.addEventListener('storage', sync);
    return () => {
      window.removeEventListener('fruitbar:unauthorized', logout);
      window.removeEventListener('storage', sync);
    };
  }, [setToken]);
  return <AuthContext.Provider value={{ token, setToken, claims: tokenClaims(token || '') }}>{children}</AuthContext.Provider>;
}
export default function useToken() {
  const auth = useContext(AuthContext);
  if (!auth) throw new Error('useToken must be used within AuthProvider.');
  return auth;
}
