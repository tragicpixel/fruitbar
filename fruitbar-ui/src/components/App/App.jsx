import React from 'react';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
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
function AuthenticatedApp() {
  const { token, setToken, claims } = useToken();
  if (!token) return <Login setToken={setToken} />;
  return <div className="wrapper">
    <header><h1>Fruitbar</h1><Navbar /></header>
    <main><Routes>
      <Route path="/user" element={claims.UserRole === 'admin' ? <ViewEditUser /> : <p>User administration requires an administrator account.</p>} />
      <Route path="/users" element={claims.UserRole === 'admin' ? <ListUsers /> : <p>User administration requires an administrator account.</p>} />
      <Route path="/product" element={<ViewEditProduct />} />
      <Route path="/products" element={<ListProducts />} />
      <Route path="/order" element={<ViewEditOrder />} />
      <Route path="/orders" element={<ListOrders />} />
      <Route path="*" element={<Navigate to="/products" replace />} />
    </Routes></main>
  </div>;
}
export default function App() {
  return <AuthProvider><BrowserRouter><AuthenticatedApp /></BrowserRouter></AuthProvider>;
}
