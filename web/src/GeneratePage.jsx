import React, { useState } from 'react';
import { api } from './api.js';

export const LEVELS = [
  ['basic', 'Базовый'],
  ['intermediate', 'Средний'],
  ['advanced', 'Продвинутый'],
];
export const levelName = (v) => LEVELS.find(([id]) => id === v)?.[1] || v;
export const typeName = (v) => (v === 'test' ? 'Тест' : 'Конспект');

export function Chips({ type, level }) {
  return (
    <span>
      <span className="chip chip-type">{typeName(type)}</span>
      <span className={'chip chip-level-' + level}>{levelName(level)}</span>
    </span>
  );
}

// Экран «Генерация материала»: слева форма (тема со счётчиком символов, уровень,
// переключатель Конспект/Тест, число вопросов для теста), справа — результат.
export default function GeneratePage() {
  const [topic, setTopic] = useState('');
  const [level, setLevel] = useState('intermediate');
  const [type, setType] = useState('notes');
  const [qCount, setQCount] = useState(5);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState(null); // {topic, level, type, content, remaining}
  const [saved, setSaved] = useState(false);

  const submit = async (e) => {
    e.preventDefault();
    setError('');
    if (!topic.trim() || topic.trim().length > 200) {
      setError('Введите тему материала (от 1 до 200 символов)');
      return;
    }
    setBusy(true);
    try {
      const d = await api.generate({
        topic: topic.trim(),
        level,
        type,
        question_count: type === 'test' ? Number(qCount) : 0,
      });
      setResult(d);
      setSaved(false);
    } catch (err) {
      setError(err.message || 'Не удалось получить ответ от языковой модели.');
    } finally {
      setBusy(false);
    }
  };

  const save = async () => {
    setError('');
    try {
      await api.saveMat({ topic: result.topic, level: result.level, type: result.type, content: result.content });
      setSaved(true);
    } catch (err) {
      setError(err.message);
    }
  };

  return (
    <div className="page">
      <h1 className="page-title">Генерация материала</h1>
      <p className="page-sub">Укажите параметры — система подготовит конспект или тест.</p>

      <div className="gen-layout">
        <form className="card" onSubmit={submit}>
          <div className="field">
            <label htmlFor="topic">Тема</label>
            <input id="topic" maxLength={200} value={topic}
                   onChange={(e) => setTopic(e.target.value)}
                   placeholder="Например: Реляционные базы данных" />
            <div className="hint">{topic.length} / 200 символов</div>
          </div>

          <div className="field">
            <label htmlFor="level">Уровень сложности</label>
            <select id="level" value={level} onChange={(e) => setLevel(e.target.value)}>
              {LEVELS.map(([id, name]) => <option key={id} value={id}>{name}</option>)}
            </select>
          </div>

          <div className="field">
            <label>Тип материала</label>
            <div className="segmented">
              <button type="button" className={'seg-btn' + (type === 'notes' ? ' active' : '')}
                      onClick={() => setType('notes')}>Конспект</button>
              <button type="button" className={'seg-btn' + (type === 'test' ? ' active' : '')}
                      onClick={() => setType('test')}>Тест</button>
            </div>
          </div>

          {type === 'test' && (
            <div className="field">
              <label htmlFor="qc">Число вопросов</label>
              <input id="qc" type="number" min={5} max={20} value={qCount}
                     onChange={(e) => setQCount(e.target.value)} />
              <div className="hint">От 5 до 20</div>
            </div>
          )}

          {error && <div className="alert alert-error">{error}</div>}

          <button className="btn btn-block" disabled={busy}>
            {busy && <span className="spin" />}
            {busy ? 'Генерация…' : 'Сгенерировать'}
          </button>
          {result?.remaining !== undefined && (
            <div className="quota">Осталось запросов в этот час: {result.remaining} из 10</div>
          )}
        </form>

        <div className="card">
          {!result && !busy && (
            <div className="placeholder">
              <b>Здесь появится результат</b>
              Заполните форму и нажмите «Сгенерировать».
            </div>
          )}
          {busy && <div className="placeholder"><b>Генерируем материал…</b>Обычно это занимает несколько секунд.</div>}
          {result && !busy && (
            <>
              <div className="result-head"><Chips type={result.type} level={result.level} /></div>
              <div className="result-title">{result.content?.title || result.topic}</div>
              {result.type === 'notes'
                ? <NotesView notes={result.content} />
                : <TestView test={result.content} />}
              <div className="actions-bar">
                <button className="btn" onClick={save} disabled={saved}>
                  {saved ? 'Сохранено ✓' : 'Сохранить'}
                </button>
                <a className="btn btn-secondary" href="#/materials">К моим материалам</a>
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  );
}

export function NotesView({ notes }) {
  return (
    <div>
      {(notes?.sections || []).map((s, i) => (
        <section key={i}>
          <h3 className="section-h">{s.heading}</h3>
          <p className="section-p">{s.text}</p>
        </section>
      ))}
    </div>
  );
}

const LETTERS = ['А', 'Б', 'В', 'Г'];

// Интерактивный тест: выбор ответа, проверка, подсчёт результата.
export function TestView({ test, showAnswers = false }) {
  const questions = test?.questions || [];
  const [answers, setAnswers] = useState({});
  const [checked, setChecked] = useState(false);

  const answered = Object.keys(answers).length;
  const score = questions.reduce((acc, q, i) => acc + (answers[i] === q.correct ? 1 : 0), 0);

  return (
    <div>
      {questions.map((q, qi) => (
        <div key={qi}>
          <div className="q-title">{qi + 1}. {q.text}</div>
          {q.options.map((opt, oi) => {
            let cls = 'opt';
            if (checked || showAnswers) {
              if (oi === q.correct) cls += ' correct';
              else if (answers[qi] === oi) cls += ' wrong';
            } else if (answers[qi] === oi) cls += ' selected';
            return (
              <button type="button" key={oi} className={cls}
                      disabled={checked || showAnswers}
                      onClick={() => setAnswers((a) => ({ ...a, [qi]: oi }))}>
                {LETTERS[oi]}) {opt}
              </button>
            );
          })}
        </div>
      ))}
      {!showAnswers && (
        <div className="actions-bar">
          <button className="btn" disabled={answered < questions.length} onClick={() => setChecked(true)}>
            {checked ? 'Проверено' : 'Проверить ответы'}
          </button>
          {!checked && answered < questions.length && (
            <span className="hint" style={{ alignSelf: 'center' }}>
              Отвечено {answered} из {questions.length}
            </span>
          )}
        </div>
      )}
      {(checked || showAnswers) && (
        <div className="score">Результат: {score} из {questions.length}</div>
      )}
    </div>
  );
}
