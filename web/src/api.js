// Тонкий клиент REST API StudyAI. Все ответы в формате {error,message} при ошибках.
async function req(method, url, body) {
  const res = await fetch(url, {
    method,
    credentials: 'same-origin',
    headers: body ? { 'Content-Type': 'application/json' } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  let data = null;
  try { data = await res.json(); } catch { /* пустое тело */ }
  if (!res.ok) {
    const err = new Error(data?.message || `Запрос завершился с кодом ${res.status}`);
    err.status = res.status;
    err.code = data?.error;
    throw err;
  }
  return data;
}

export const api = {
  me:        ()          => req('GET',    '/api/auth/me'),
  login:     (b)         => req('POST',   '/api/auth/login', b),
  register:  (b)         => req('POST',   '/api/auth/register', b),
  logout:    ()          => req('POST',   '/api/auth/logout'),
  generate:  (b)         => req('POST',   '/api/generate', b),
  saveMat:   (b)         => req('POST',   '/api/materials', b),
  listMats:  (params)    => req('GET',    '/api/materials?' + new URLSearchParams(params)),
  getMat:    (id)        => req('GET',    `/api/materials/${id}`),
  deleteMat: (id)        => req('DELETE', `/api/materials/${id}`),
};
