import React from 'react';
import { NavLink } from 'react-router-dom';
import useToken from '../App/useToken';
export default function Navbar() {
  const { setToken, claims } = useToken();
  return <nav aria-label="Main navigation">
    <NavLink to="/products">Products</NavLink>
    <NavLink to="/orders">Orders</NavLink>
    {claims.UserRole === 'admin' && <NavLink to="/users">Users</NavLink>}
    <button type="button" onClick={() => setToken(null)}>Log out</button>
  </nav>;
}
