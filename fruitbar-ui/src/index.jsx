import React from 'react';
import { createRoot } from 'react-dom/client';
import './index.css';
import App, { createAppRouter } from './components/App/App';
const router = createAppRouter();
createRoot(document.getElementById('root')).render(<React.StrictMode><App router={router} /></React.StrictMode>);
