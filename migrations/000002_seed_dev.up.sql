-- 000002_seed_dev.up.sql
-- Тестовые данные для разработки. Миграция помечена как *_seed_* и
-- применяется сервером только при APP_ENV=dev (подраздел 2.43).
--
-- Данные искусственные: домен example.com зарезервирован для примеров,
-- персональные данные не используются. Пароль обоих пользователей —
-- password123, в БД хранится только хэш bcrypt.

INSERT INTO users (email, password_hash) VALUES
    ('teacher@example.com', '$2a$10$HB1PrTaJjq0GDYmGl0iSxu5hwtV8ybRXekZSQ3c1BR8ZdAyIDoGyO'),
    ('student@example.com', '$2a$10$HB1PrTaJjq0GDYmGl0iSxu5hwtV8ybRXekZSQ3c1BR8ZdAyIDoGyO')
ON CONFLICT (email) DO NOTHING;

-- Шесть материалов преподавателя: оба типа и все уровни подготовки.
INSERT INTO materials (user_id, topic, material_type, level, content, content_hash)
SELECT u.id, 'Нормализация баз данных', 'notes', 'basic',
       '{"title":"Нормализация баз данных","sections":[{"heading":"Зачем нужна нормализация","text":"Нормализация устраняет дублирование данных и аномалии обновления. Таблица приводится к виду, в котором каждый факт хранится один раз."},{"heading":"Первая нормальная форма","text":"Все атрибуты атомарны: в ячейке одно значение, повторяющиеся группы вынесены в отдельную таблицу. Это первый шаг к согласованности."},{"heading":"Вторая и третья формы","text":"Вторая форма требует полной зависимости от первичного ключа, третья — отсутствия транзитивных зависимостей. На практике чаще всего достаточно третьей формы."}]}'::jsonb,
       '93506de425e7078bbf90f073cd8d4b94d4a0fcbe675ba4c868bb81d2dee729ed'
FROM users u
WHERE u.email = 'teacher@example.com'
ON CONFLICT DO NOTHING;

INSERT INTO materials (user_id, topic, material_type, level, content, content_hash)
SELECT u.id, 'Индексы в PostgreSQL', 'notes', 'intermediate',
       '{"title":"Индексы в PostgreSQL","sections":[{"heading":"Назначение индекса","text":"Индекс — дополнительная структура, ускоряющая поиск строк по условию. B-tree подходит для сравнений и сортировки, GIN — для полнотекстового поиска и jsonb."},{"heading":"Стоимость индексов","text":"Каждый индекс замедляет вставку и обновление, потому что его нужно поддерживать. Индекс по колонке с низкой селективностью обычно не используется планировщиком."},{"heading":"Как проверить использование","text":"Команда EXPLAIN (ANALYZE, BUFFERS) показывает план запроса. Seq Scan при большой таблице — признак того, что индекс не применяется."}]}'::jsonb,
       '7f0440f9f2145b63089e9281e0e123864a587c5fe73c48b8f6c7c45b7194eb43'
FROM users u
WHERE u.email = 'teacher@example.com'
ON CONFLICT DO NOTHING;

INSERT INTO materials (user_id, topic, material_type, level, content, content_hash)
SELECT u.id, 'Транзакции и ACID', 'test', 'advanced',
       '{"title":"Транзакции и ACID","questions":[{"text":"Что означает буква A в аббревиатуре ACID?","options":["Атомарность","Доступность","Архивация","Аутентификация"],"correct":0},{"text":"Какой уровень изоляции в PostgreSQL используется по умолчанию?","options":["Read uncommitted","Read committed","Repeatable read","Serializable"],"correct":1},{"text":"Что произойдёт при откате транзакции?","options":["Изменения сохранятся","Изменения отменятся","Таблица удалится","Соединение закроется"],"correct":1},{"text":"Какая команда фиксирует изменения транзакции?","options":["SAVEPOINT","ROLLBACK","COMMIT","VACUUM"],"correct":2},{"text":"Что защищает свойство изоляции?","options":["Потерю данных при сбое","Одновременные транзакции друг от друга","Доступ по паролю","Размер журнала"],"correct":1}]}'::jsonb,
       '9d9f70b5742ef8c05f440785fa223fbf748db541b916128b698093e3d06158b9'
FROM users u
WHERE u.email = 'teacher@example.com'
ON CONFLICT DO NOTHING;

INSERT INTO materials (user_id, topic, material_type, level, content, content_hash)
SELECT u.id, 'Связи и ключи в реляционной модели', 'notes', 'intermediate',
       '{"title":"Связи и ключи в реляционной модели","sections":[{"heading":"Первичный ключ","text":"Первичный ключ однозначно определяет строку и не может быть пустым. Суррогатный ключ BIGSERIAL удобнее естественного: он не меняется."},{"heading":"Внешний ключ","text":"Внешний ключ ссылается на строку другой таблицы и обеспечивает ссылочную целостность. Вариант ON DELETE CASCADE удаляет зависимые строки вместе с родительской."},{"heading":"Связь один ко многим","text":"Связь реализуется внешним ключом на стороне «многие». Связь многие ко многим требует отдельной таблицы-связки с составным ключом."}]}'::jsonb,
       'ee1d5fe738eafa73dce7c55ee46885b2ffb42262a9073f83eaee92c2d8084199'
FROM users u
WHERE u.email = 'teacher@example.com'
ON CONFLICT DO NOTHING;

INSERT INTO materials (user_id, topic, material_type, level, content, content_hash)
SELECT u.id, 'Соединения таблиц в SQL', 'test', 'basic',
       '{"title":"Соединения таблиц в SQL","questions":[{"text":"Какое соединение вернёт только совпадающие строки?","options":["LEFT JOIN","RIGHT JOIN","INNER JOIN","FULL JOIN"],"correct":2},{"text":"Что вернёт LEFT JOIN, если в правой таблице нет совпадений?","options":["Ничего","Строку с NULL справа","Ошибку","Все строки правой таблицы"],"correct":1},{"text":"Чем CROSS JOIN отличается от остальных?","options":["Не требует условия","Удаляет дубли","Сортирует результат","Работает только с двумя колонками"],"correct":0},{"text":"Что делает условие в ON при INNER JOIN?","options":["Ограничивает пары строк","Сортирует вывод","Меняет тип колонки","Создаёт индекс"],"correct":0},{"text":"Какой оператор объединяет результаты двух запросов без удаления повторов?","options":["UNION","UNION ALL","JOIN","EXCEPT"],"correct":1}]}'::jsonb,
       'e23f507a3674720cd6eab1e88498d7031a05837043d5a1ba1b3029f20b4d7540'
FROM users u
WHERE u.email = 'teacher@example.com'
ON CONFLICT DO NOTHING;

INSERT INTO materials (user_id, topic, material_type, level, content, content_hash)
SELECT u.id, 'Планирование запросов', 'test', 'advanced',
       '{"title":"Планирование запросов","questions":[{"text":"Какая команда показывает план выполнения запроса?","options":["SHOW PLAN","EXPLAIN","DESCRIBE","ANALYZE TABLE"],"correct":1},{"text":"Что означает Seq Scan в плане?","options":["Поиск по индексу","Последовательное чтение таблицы","Сортировку","Соединение"],"correct":1},{"text":"Что делает ANALYZE в EXPLAIN?","options":["Выполняет запрос и показывает факты","Создаёт индекс","Удаляет статистику","Блокирует таблицу"],"correct":0},{"text":"Зачем нужна статистика планировщику?","options":["Для оценки числа строк","Для хранения данных","Для проверки прав","Для сжатия таблиц"],"correct":0},{"text":"Какой параметр ограничивает число строк в результате?","options":["OFFSET","LIMIT","ORDER","HAVING"],"correct":1}]}'::jsonb,
       'd952eb83e96a52a84547fd9832714ad48aa8c33ab9910af3cab5d96a456a7e2e'
FROM users u
WHERE u.email = 'teacher@example.com'
ON CONFLICT DO NOTHING;

-- Три обращения к модели: два успешных и одно неудачное с тремя попытками.
-- Нужны для проверки расчёта лимита: он считается по created_at.
INSERT INTO generation_requests (user_id, status, attempts, created_at)
SELECT u.id, r.status, r.attempts, now() - r.ago
FROM users u
JOIN (VALUES
    ('success', 1, interval '90 minutes'),
    ('success', 2, interval '45 minutes'),
    ('failed',  3, interval '10 minutes')
) AS r(status, attempts, ago) ON true
WHERE u.email = 'teacher@example.com'
ON CONFLICT DO NOTHING;
