import React, { useState } from 'react';
import { api } from './api.js';

// Экран «Вход и регистрация» по макету Figma: карточка с вкладками Вход/Регистрация,
// поля e-mail + пароль, подсказка «Не менее 8 символов», красные блоки ошибок.
export default function AuthPage({ onAuth }) {
  const [tab, setTab] = useState('login'); // login | register
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = async (e) => {
    e.preventDefault();
    setError('');
    if (tab === 'register' && password.length < 8) {
      setError('Пароль слишком короткий: введите не менее 8 символов');
      return;
    }
    setBusy(true);
    try {
      const d = tab === 'login'
        ? await api.login({ email, password })
        : await api.register({ email, password });
      onAuth(d.user);
    } catch (err) {
      setError(err.message || 'Не удалось выполнить запрос к серверу');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="page page-narrow">
      <h1 className="page-title" style={{ textAlign: 'center', color: 'var(--primary)', marginTop: 48 }}>StudyAI</h1>
      <p className="page-sub" style={{ textAlign: 'center' }}>Конспекты и тесты по вашей теме за минуту</p>
      <form className="card" onSubmit={submit}>
        <div className="auth-tabs">
          <button type="button" className={'auth-tab' + (tab === 'login' ? ' active' : '')}
                  onClick={() => { setTab('login'); setError(''); }}>Вход</button>
          <button type="button" className={'auth-tab' + (tab === 'register' ? ' active' : '')}
                  onClick={() => { setTab('register'); setError(''); }}>Регистрация</button>
        </div>

        {error && <div className="alert alert-error">{error}</div>}

        <div className="field">
          <label htmlFor="email">Адрес электронной почты</label>
          <input id="email" type="email" required autoComplete="username"
                 value={email} onChange={(e) => setEmail(e.target.value)} placeholder="student@example.ru" />
        </div>
        <div className="field">
          <label htmlFor="password">Пароль</label>
          <input id="password" type="password" required autoComplete={tab === 'login' ? 'current-password' : 'new-password'}
                 value={password} onChange={(e) => setPassword(e.target.value)} />
          {tab === 'register' && <div className="hint">Не менее 8 символов</div>}
        </div>

        <button className="btn btn-block" disabled={busy}>
          {busy && <span className="spin" />}
          {tab === 'login' ? 'Войти' : 'Зарегистрироваться'}
        </button>
      </form>
    </div>
  );
}
