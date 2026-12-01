# StudyAI — серверная часть на Go

Учебный проект: сервис, который по теме, уровню подготовки и типу материала
генерирует конспект или тест с помощью языковой модели, сохраняет материалы и
ищет их по названию.

Код соответствует практической работе 5.1 (разделы 2.39–2.50): многослойная
архитектура, REST API, PostgreSQL, адаптер модели, тесты и отладка.

---

## 1. Быстрый старт (без PostgreSQL и без ключа API)

Самый простой способ увидеть, что всё работает. Нужен только Go 1.24 или
новее — скачать: <https://go.dev/dl/>.

```powershell
cd C:\Users\over\Desktop\studyAI
go run ./cmd/server -demo
```

В консоли появится:

```
level=INFO msg="HTTP-сервер слушает" addr=:8080 url=http://localhost:8080
```

Откройте в браузере <http://localhost:8080> — откроется демонстрационная
страница: регистрация, генерация конспекта или теста, сохранение, поиск и
удаление. Данные хранятся в памяти и пропадают при остановке сервера — это
нормально для демонстрации. Остановка: `Ctrl+C`.

Флаг `-demo` включает два упрощения: хранилище в памяти вместо PostgreSQL и
`FakeProvider` вместо реальной модели. Всё остальное — настоящий код: те же
сервисы, те же проверки, те же ответы API.

---

## 2. Полный запуск с PostgreSQL

Нужны Docker Desktop и Go.

```powershell
cd C:\Users\over\Desktop\studyAI

# 1. База данных в контейнере (порт 5432)
docker compose up -d

# 2. Файл настроек: копия шаблона
Copy-Item .env.example .env

# 3. Запуск: сервер сам применит миграции и тестовые данные (APP_ENV=dev)
go run ./cmd/server
```

Что должно быть в консоли:

```
msg="применены миграции" versions=[000001_init 000002_seed_dev]
msg="HTTP-сервер слушает" addr=:8080
```

Проверка:

```powershell
curl.exe -s http://localhost:8080/api/health
# {"status":"ok","db":"ok","env":"dev"}
```

Тестовые пользователи (появляются только при `APP_ENV=dev`):

| Адрес | Пароль |
|---|---|
| teacher@example.com | password123 |
| student@example.com | password123 |

### Если Docker не установлен

Вариант А — демонстрационный режим из раздела 1 (ничего ставить не нужно).

Вариант Б — установить PostgreSQL 16 локально и указать в `.env` строку
подключения вида
`postgres://studyai:studyai@localhost:5432/studyai?sslmode=disable`.
Важно создать базу с локалью `ru_RU.UTF-8`, иначе поиск по кириллице без учёта
регистра не сработает (это одна из ошибок, разобранных в таблице 45).

---

## 3. Переменные окружения

Все настройки читаются из окружения, локально — из файла `.env`
(шаблон: `.env.example`). Секретов в коде нет (NFR-04).

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `DATABASE_URL` | — (обязательна) | Строка подключения PostgreSQL |
| `JWT_SECRET` | — (обязательна) | Ключ подписи токенов, не короче 16 символов |
| `LLM_PROVIDER` | `openai` | `openai` — реальная модель, `fake` — учебная заглушка |
| `LLM_API_URL` | `https://api.openai.com/v1/chat/completions` | Адрес API, совместимого с OpenAI |
| `LLM_API_KEY` | — | Ключ поставщика (обязателен при `LLM_PROVIDER=openai`) |
| `LLM_MODEL` | `gpt-4o-mini` | Имя модели |
| `LLM_TIMEOUT` | `60s` | Общий срок ожидания всех попыток |
| `RATE_LIMIT_PER_HOUR` | `10` | Генераций в час на пользователя |
| `COOKIE_SECURE` | `false` | `true` только за HTTPS: иначе браузер не вернёт cookie |
| `HTTP_ADDR` | `:8080` | Адрес и порт сервера |
| `APP_ENV` | `dev` | `dev` включает тестовые данные, `prod` — нет |
| `STORE` | `postgres` | `postgres` или `memory` |
| `LLM_FAKE_MODE` | `ok` | Режим заглушки для отладки (см. раздел 8) |

Если обязательная настройка не задана, сервер завершается с понятным
сообщением **до** запуска HTTP-сервера, например:

```
ошибка запуска: config: не задан DATABASE_URL – укажите строку подключения
PostgreSQL (…) или запустите демонстрационный режим: go run ./cmd/server -demo
```

---

## 4. Структура проекта

```
studyai/
├── cmd/server/main.go            точка входа, сборка зависимостей
├── internal/
│   ├── config/                   чтение и проверка настроек
│   ├── domain/                   модели, проверки, общие ошибки
│   ├── auth/                     bcrypt и JWT
│   ├── repository/               pgxpool-репозитории, миграции, memory-хранилище
│   ├── llm/                      адаптер модели, FakeProvider
│   ├── service/                  бизнес-логика: auth, generation, materials
│   └── httpapi/                  маршруты, обработчики, middleware, DTO
├── migrations/                   SQL-схема и тестовые данные
├── docs/                         коллекция Postman
├── docker-compose.yml            PostgreSQL 16
└── .env.example, go.mod, go.sum, README.md
```

Зависимости направлены только вниз: `httpapi → service → repository → domain`.
Пакет `domain` не импортирует ничего из проекта. Внешняя модель доступна только
через интерфейс `llm.Provider`.

### Где что искать

| Вопрос | Файл |
|---|---|
| Какие поля у модели и как они проверяются | `internal/domain/params.go`, `content.go` |
| Как считается `content_hash` | `internal/domain/content.go` (`ContentHash`) |
| Как строится промпт для модели | `internal/service/prompt.go` |
| Как проверяется ответ модели | `internal/service/validator.go` |
| Цикл повторов и лимит запросов | `internal/service/generation.go` |
| SQL-запросы | `internal/repository/*.go` |
| Коды ошибок HTTP | `internal/httpapi/errors.go` |
| Cookie и JWT | `internal/httpapi/middleware.go`, `auth_handlers.go` |

---

## 5. REST API

Все маршруты, кроме `/api/health`, `/api/auth/register`, `/api/auth/login` и
`/api/auth/logout`, требуют cookie с токеном (её выдаёт вход) или заголовок
`Authorization: Bearer <токен>`.

| Метод | Маршрут | Назначение | Успех |
|---|---|---|---|
| GET | `/api/health` | Состояние сервера и БД | 200 |
| POST | `/api/auth/register` | Регистрация | 201 |
| POST | `/api/auth/login` | Вход | 200 |
| POST | `/api/auth/logout` | Выход | 204 |
| GET | `/api/auth/me` | Текущий пользователь | 200 |
| POST | `/api/generate` | Генерация материала | 200 |
| POST | `/api/materials` | Сохранение материала | 201 |
| GET | `/api/materials` | Список, фильтры `q`, `type`, `level` | 200 |
| GET | `/api/materials/{id}` | Просмотр материала | 200 |
| DELETE | `/api/materials/{id}` | Удаление материала | 204 |

Пример генерации теста:

```powershell
curl.exe -s -c cookies.txt -X POST http://localhost:8080/api/auth/login `
  -H "Content-Type: application/json" `
  -d '{"email":"teacher@example.com","password":"password123"}'

curl.exe -s -b cookies.txt -X POST http://localhost:8080/api/generate `
  -H "Content-Type: application/json" `
  -d '{"topic":"Индексы в PostgreSQL","level":"intermediate","type":"test","question_count":5}'
```

В PowerShell с русским текстом удобнее передавать тело из файла:
`-d "@body.json"` (файл должен быть в UTF-8 без BOM).

Ответ:

```json
{
  "topic": "Индексы в PostgreSQL",
  "level": "intermediate",
  "type": "test",
  "question_count": 5,
  "content": {"title": "...", "questions": [{"text": "...", "options": ["...", "...", "...", "..."], "correct": 0}]},
  "attempts": 1,
  "remaining": 9
}
```

### Ошибки

Единый формат:

```json
{"error": "validation_error", "message": "тема должна содержать от 1 до 200 символов", "field": "topic"}
```

| Код | `error` | Когда |
|---|---|---|
| 400 | `validation_error` | Недопустимые поля (поле указано в `field`) |
| 401 | `invalid_credentials` | Неверный адрес или пароль |
| 401 | `unauthorized` | Нет токена или он истёк |
| 404 | `not_found` | Материала нет или он чужой |
| 409 | `duplicate` | Адрес занят или материал уже сохранён |
| 429 | `rate_limited` | Лимит часа исчерпан (`retry_after_min`) |
| 502 | `invalid_structure` | Модель трижды вернула неверную структуру |
| 503 | `llm_unavailable` | Модель недоступна или 429 от поставщика |
| 504 | `llm_timeout` | Истёк `LLM_TIMEOUT` |
| 500 | `internal_error` | Внутренняя ошибка; подробности только в журнале |

---

## 6. Тесты

```powershell
go test ./...                    # все тесты
go test ./... -count=1           # без кэша
go test ./internal/service -v    # один пакет подробно
go test ./... -cover             # с покрытием
```

Что покрыто:

- `internal/domain` — границы темы (0, 1, 200, 201 символ, 120 русских букв),
  число вопросов (4, 5, 20, 21), уровни и типы, структура конспекта и теста,
  совпадение `content_hash` при разных пробелах;
- `internal/auth` — bcrypt с солью, длина пароля, JWT: выпуск, истечение,
  чужая подпись, изменение токена;
- `internal/config` — обязательные настройки, значения по умолчанию, разбор
  чисел и длительностей, демонстрационный режим;
- `internal/service` — промпт, валидатор (обёртка ```` ```json ````, `null`,
  битый JSON, неверное число вопросов), цикл повторов, лимит, материалы;
- `internal/repository` — уникальность адреса и хэша, фильтры, порядок,
  обращение с чужими записями;
- `internal/llm` — разбор ответа поставщика, коды 429/500/401, тайм-аут, режимы
  заглушки;
- `internal/httpapi` — сквозной сценарий через `httptest`: регистрация →
  генерация → сохранение → поиск → просмотр → удаление → выход, а также 400,
  401, 404, 409, 429, 502, 504.

Тесты не требуют PostgreSQL и сети: хранилище в памяти, модель — заглушка.

---

## 7. Миграции

Применяются автоматически при старте (при `STORE=postgres`). Учёт ведётся в
таблице `schema_migrations`, поэтому повторный запуск ничего не делает.

```powershell
go run ./cmd/server -migrate       # применить миграции и выйти
```

Файлы:

- `000001_init.up.sql` — таблицы `users`, `materials`, `generation_requests`,
  ограничения CHECK и индексы;
- `000001_init.down.sql` — откат;
- `000002_seed_dev.up.sql` — тестовые данные, применяются только при
  `APP_ENV=dev`.

Откат вручную (например, чтобы пересоздать базу):

```powershell
docker compose down -v            # удалить контейнер вместе с данными
docker compose up -d              # создать пустую базу заново
```

---

## 8. Отладка

**Точки останова.** В VS Code: открыть папку проекта, поставить `F5` при
установленном расширении Go (используется Delve). Удобные места: `Generate` в
`internal/service/generation.go` (цикл повторов), `writeError` в
`internal/httpapi/errors.go` (сопоставление ошибок и кодов).

**Проверка ветвей ошибок без ключа API.** Переменная `LLM_FAKE_MODE`:

| Значение | Поведение |
|---|---|
| `ok` | Корректный ответ |
| `broken` | Обрывок JSON — сработают 3 попытки и ответ 502 |
| `null` | Литерал `null` — тоже 502 |
| `wrong_count` | На один вопрос больше заказанного — 502 |
| `timeout` | Ожидание до тайм-аута — 504 |
| `error` | Поставщик недоступен — 503 |
| `rate_limited` | Ответ 429 от поставщика — 503 |

```powershell
$env:LLM_FAKE_MODE = "broken"
$env:LLM_PROVIDER = "fake"
$env:STORE = "memory"
$env:JWT_SECRET = "dev-secret-0123456789"
go run ./cmd/server
```

**Журнал.** Структурный `log/slog`: в `APP_ENV=dev` — текстовый, иначе JSON.
Пишутся метод, путь, код ответа, длительность, аварии со стеком и сбои модели.

---

## 9. Частые проблемы

| Симптом | Причина и решение |
|---|---|
| `не задан DATABASE_URL` | Нет `.env` или переменной; запустите `-demo` либо создайте `.env` |
| `подключение к PostgreSQL: …` | Контейнер не запущен: `docker compose up -d` |
| `bind: Only one usage of each socket address` | Порт 8080 занят: `$env:HTTP_ADDR=":8081"` |
| После входа все запросы 401 | `COOKIE_SECURE=true` при работе по HTTP — поставьте `false` |
| Поиск по кириллице не находит | База создана без локали `ru_RU.UTF-8`: `docker compose down -v` и заново |
| `истёк срок ожидания модели` | `LLM_TIMEOUT` мал или сеть недоступна; для проверки `LLM_PROVIDER=fake` |
| `go: cannot find module` | Выполните `go mod tidy` в каталоге проекта |
| Кириллица в консоли Windows — «кракозябры» | Это кодировка консоли, не ошибка: `chcp 65001` |

---

## 10. Что дальше (практическая работа 5.2)

Серверная часть готова полностью. Осталось клиентское приложение React:

- каталог `web/` с Vite + TypeScript;
- экраны S1–S4, компоненты из таблицы 33;
- `npm run build` собирает `web/dist`, и сервер начинает раздавать SPA вместо
  демонстрационной страницы (достаточно перезапустить сервер).

Пока `web/dist` нет, сервер отдаёт встроенную демонстрационную страницу — она
позволяет проверять API в браузере и не мешает сборке React.
