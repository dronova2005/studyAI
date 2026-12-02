import React, { useEffect, useState } from 'react';
import { api } from './api.js';
import { Chips, LEVELS } from './GeneratePage.jsx';

const fmtDate = (iso) => new Date(iso).toLocaleDateString('ru-RU');

// Экран «Мои материалы»: поиск по теме, фильтры типа/уровня, список карточек.
export default function MaterialsPage() {
  const [q, setQ] = useState('');
  const [type, setType] = useState('');
  const [level, setLevel] = useState('');
  const [items, setItems] = useState(null);
  const [error, setError] = useState('');

  useEffect(() => {
    let alive = true;
    const t = setTimeout(() => {
      api.listMats({ q, type, level })
        .then((d) => alive && (setItems(d.items), setError('')))
        .catch((e) => alive && setError(e.message));
    }, q ? 300 : 0); // debounce для текстового поиска
    return () => { alive = false; clearTimeout(t); };
  }, [q, type, level]);

  return (
    <div className="page">
      <h1 className="page-title">Мои материалы</h1>
      <p className="page-sub">Сохранённые конспекты и тесты</p>

      <div className="filters">
        <input placeholder="Поиск по теме" value={q} onChange={(e) => setQ(e.target.value)} />
        <select value={type} onChange={(e) => setType(e.target.value)}>
          <option value="">Все типы</option>
          <option value="notes">Конспект</option>
          <option value="test">Тест</option>
        </select>
        <select value={level} onChange={(e) => setLevel(e.target.value)}>
          <option value="">Все уровни</option>
          {LEVELS.map(([id, name]) => <option key={id} value={id}>{name}</option>)}
        </select>
      </div>

      {error && <div className="alert alert-error">{error}</div>}
      {!items && !error && <div className="empty">Загрузка…</div>}
      {items && items.length === 0 && (
        <div className="empty card">
          Пока ничего не найдено. Сгенерируйте материал и сохраните его — он появится здесь.
        </div>
      )}
      <div className="m-list">
        {(items || []).map((m) => (
          <a key={m.id} className="m-item" href={`#/materials/${m.id}`} style={{ textDecoration: 'none', color: 'inherit' }}>
            <span className="m-topic">{m.topic}</span>
            <Chips type={m.type} level={m.level} />
            <span className="m-date">{fmtDate(m.created_at)}</span>
          </a>
        ))}
      </div>
    </div>
  );
}
