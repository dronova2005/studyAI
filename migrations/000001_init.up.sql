-- 000001_init.up.sql
-- Начальная схема БД StudyAI: пользователи, материалы, обращения к модели.
-- Таблицы, ключи, ограничения и индексы соответствуют таблице 38.
--
-- Миграция выполняется в транзакции силами сервера (repository.RunMigrations),
-- поэтому отдельный BEGIN/COMMIT в файле не нужен.

CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    email         VARCHAR(254) NOT NULL,
    password_hash TEXT         NOT NULL,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT users_email_unique UNIQUE (email)
);

CREATE TABLE materials (
    id            BIGSERIAL PRIMARY KEY,
    user_id       BIGINT       NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    topic         VARCHAR(200) NOT NULL,
    material_type VARCHAR(10)  NOT NULL,
    level         VARCHAR(12)  NOT NULL,
    content       JSONB        NOT NULL,
    -- SHA-256 в шестнадцатеричном виде занимает ровно 64 символа.
    content_hash  CHAR(64)     NOT NULL,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT materials_type_check
        CHECK (material_type IN ('notes', 'test')),
    CONSTRAINT materials_level_check
        CHECK (level IN ('basic', 'intermediate', 'advanced')),
    CONSTRAINT materials_topic_length_check
        CHECK (char_length(topic) BETWEEN 1 AND 200),
    CONSTRAINT materials_content_hash_format_check
        CHECK (content_hash::text ~ '^[0-9a-f]{64}$'),
    -- Защита от дублей: одинаковое содержимое одного пользователя не
    -- сохраняется дважды (FR-10).
    CONSTRAINT materials_user_content_unique UNIQUE (user_id, content_hash)
);

-- Список материалов всегда упорядочен по дате и ограничен владельцем (FR-11).
CREATE INDEX materials_user_created_idx
    ON materials (user_id, created_at DESC);

-- Фильтры по типу и уровню выполняются по этому индексу.
CREATE INDEX materials_user_type_level_idx
    ON materials (user_id, material_type, level);

CREATE TABLE generation_requests (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    status     VARCHAR(10) NOT NULL,
    attempts   SMALLINT    NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT generation_requests_status_check
        CHECK (status IN ('success', 'failed')),
    -- Одна запись хранит число попыток, поэтому повторы по FR-08 не
    -- уменьшают лимит пользователя.
    CONSTRAINT generation_requests_attempts_check
        CHECK (attempts BETWEEN 1 AND 3)
);

-- Расчёт лимита: количество обращений пользователя за последний час (FR-15).
CREATE INDEX generation_requests_user_created_idx
    ON generation_requests (user_id, created_at);
