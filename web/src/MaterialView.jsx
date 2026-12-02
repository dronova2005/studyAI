import React, { useEffect, useState } from 'react';
import { api } from './api.js';
import { Chips, NotesView, TestView } from './GeneratePage.jsx';

const fmtDate = (iso) => new Date(iso).toLocaleDateString('ru-RU');

// Экран просмотра сохранённого материала + модальное окно подтверждения удаления
// (как в макете «Удалить материал?» с затемнением Overlay).
export default function MaterialView({ id, onDeleted }) {
  const [mat, setMat] = useState(null);
  const [error, setError] = useState('');
  const [confirmDel, setConfirmDel] = useState(false);
  const [deleting, setDeleting] = useState(false);

  useEffect(() => {
    setMat(null); setError('');
    api.getMat(id).then(setMat).catch((e) => setError(e.message));
  }, [id]);

  const remove = async () => {
    setDeleting(true);
    try {
      await api.deleteMat(id);
      onDeleted();
    } catch (e) {
      setError(e.message);
      setConfirmDel(false); setDeleting(false);
    }
  };

  if (error && !mat) return <div className="page"><div className="alert alert-error">{error}</div>
    <a className="btn btn-secondary" href="#/materials">← К списку</a></div>;
  if (!mat) return <div className="page empty">Загрузка…</div>;

  return (
    <div className="page">
      <a className="btn btn-secondary btn-sm back-link" href="#/materials">← К списку</a>
      <div className="card">
        <h1 className="page-title">{mat.topic}</h1>
        <div style={{ margin: '8px 0' }}>
          <Chips type={mat.type} level={mat.level} />
          <span className="m-date" style={{ marginLeft: 8 }}>Создан {fmtDate(mat.created_at)}</span>
        </div>
        {error && <div className="alert alert-error">{error}</div>}
        {mat.type === 'notes'
          ? <NotesView notes={mat.content} />
          : <TestView test={mat.content} />}

        <div className="actions-bar">
          <button className="btn btn-danger" onClick={() => setConfirmDel(true)}>Удалить</button>
        </div>
      </div>

      {confirmDel && (
        <div className="overlay" onClick={() => !deleting && setConfirmDel(false)}>
          <div className="dialog" onClick={(e) => e.stopPropagation()}>
            <h2>Удалить материал?</h2>
            <p>Материал «{mat.topic}» будет удалён без возможности восстановления.</p>
            <div className="dialog-actions">
              <button className="btn btn-secondary" disabled={deleting}
                      onClick={() => setConfirmDel(false)}>Отмена</button>
              <button className="btn btn-danger" disabled={deleting} onClick={remove}>
                {deleting ? 'Удаление…' : 'Удалить'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
