import React from 'react';
import { createBrowserRouter, Navigate, Route, RouterProvider, Routes } from 'react-router-dom';
import './App.css';
import Login from '../Login/Login';
import useToken, { AuthProvider } from './useToken';
import ViewEditProduct from '../ViewEditProduct/ViewEditProduct';
import ListProducts from '../ListProducts/ListProducts';
import ViewEditOrder from '../ViewEditOrder/ViewEditOrder';
import ListOrders from '../ListOrders/ListOrders';
import ListUsers from '../ListUsers/ListUsers';
import ViewEditUser from '../ViewEditUser/ViewEditUser';
import Navbar from '../Navbar/Navbar';
import Brand from '../shared/Brand';
import { UnsavedChangesProvider } from '../shared/UnsavedChanges';
function AuthenticatedApp() {
  const { token, setToken, claims } = useToken();
  if (!token) return <Login setToken={setToken} />;
  return <UnsavedChangesProvider><div className="app-shell">
    <a className="skip-link" href="#main-content">Skip to content</a>
    <header className="app-header"><div className="header-inner"><h1><Brand /></h1><Navbar /></div></header>
    <main id="main-content" className="wrapper" tabIndex="-1"><Routes>
      <Route path="/user" element={claims.UserRole === 'admin' ? <ViewEditUser /> : <p>User administration requires an administrator account.</p>} />
      <Route path="/users" element={claims.UserRole === 'admin' ? <ListUsers /> : <p>User administration requires an administrator account.</p>} />
      <Route path="/product" element={<ViewEditProduct />} />
      <Route path="/products" element={<ListProducts />} />
      <Route path="/order" element={<ViewEditOrder />} />
      <Route path="/orders" element={<ListOrders />} />
      <Route path="*" element={<Navigate to="/products" replace />} />
    </Routes></main>
  </div></UnsavedChangesProvider>;
}
export function createAppRouter() {
  return createBrowserRouter([{ path: '*', element: <AuthProvider><AuthenticatedApp /></AuthProvider> }]);
}
export default function App({ router }) {
  return <RouterProvider router={router} />;
}
