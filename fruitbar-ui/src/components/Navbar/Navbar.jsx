import React from 'react';
import { NavLink, useLocation } from 'react-router-dom';
import useToken from '../App/useToken';
import { useDiscardConfirmation } from '../shared/UnsavedChanges';
export default function Navbar() {
  const { setToken, claims } = useToken();
  const confirmDiscard = useDiscardConfirmation();
  const { pathname } = useLocation();
  const active = resource => pathname === `/${resource}` || pathname === `/${resource}s` ? 'active' : '';
  return <div className="navigation-bar"><nav aria-label="Main navigation">
    <NavLink className={active('product')} to="/products">Products</NavLink>
    <NavLink className={active('order')} to="/orders">Orders</NavLink>
    {claims.UserRole === 'admin' && <NavLink className={active('user')} to="/users">Users</NavLink>}
  </nav><div className="account-menu"><span className="account-identity"><strong>{claims.UserName || `Account ${claims.UserID}`}</strong><span className="role-label">{claims.UserRole === 'admin' ? 'Administrator' : claims.UserRole}</span></span>
    <button className="button button-secondary" type="button" onClick={() => {
      if (confirmDiscard('Log out? Your unsaved changes will be discarded.')) setToken(null);
    }}>Log out</button>
  </div></div>;
}
