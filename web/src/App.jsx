import React, { useEffect, useState } from 'react';
import { api } from './api.js';
import AuthPage from './AuthPage.jsx';
import GeneratePage from './GeneratePage.jsx';
import MaterialsPage from './MaterialsPage.jsx';
import MaterialView from './MaterialView.jsx';

// Простейший роутинг по hash: #/generate, #/materials, #/materials/:id
function useHashRoute() {
  const [hash, setHash] = useState(location.hash || '#/');
  useEffect(() => {
    const onChange = () => setHash(location.hash || '#/');
    window.addEventListener('hashchange', onChange);
    return () => window.removeEventListener('hashchange', onChange);
  }, []);
  return hash;
}

export default function App() {
  const route = useHashRoute();
  const [user, setUser] = useState(undefined); // undefined = проверка идёт

  useEffect(() => {
    api.me().then((d) => setUser(d.user)).catch(() => setUser(null));
  }, []);

  if (user === undefined) return null;
  if (!user) return <AuthPage onAuth={setUser} />;

  const navigate = (to) => { location.hash = to; };
  const logout = async () => {
    try { await api.logout(); } catch { /* токен уже недействителен */ }
    setUser(null);
    navigate('#/');
  };

  const m = route.match(/^#\/materials\/(\d+)/);
  let page;
  if (m) page = <MaterialView id={Number(m[1])} onDeleted={() => navigate('#/materials')} />;
  else if (route.startsWith('#/materials')) page = <MaterialsPage />;
  else page = <GeneratePage user={user} />;

  const active = (prefix) => 'nav-link' + (route.startsWith(prefix) ? ' active' : '');

  return (
    <>
      <header className="app-header">
        <a className="logo" href="#/" onClick={(e) => { e.preventDefault(); navigate('#/'); }}>StudyAI</a>
        <a className={active('#/generate') || (route === '#/' ? 'nav-link active' : 'nav-link')}
           href="#/generate">Генерация</a>
        <a className={active('#/materials')} href="#/materials">Мои материалы</a>
        <span className="user-email">{user.email}</span>
        <button className="btn btn-secondary btn-sm" onClick={logout}>Выйти</button>
      </header>
      {page}
    </>
  );
}
