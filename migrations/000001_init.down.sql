-- 000001_init.down.sql
-- Откат начальной схемы: таблицы удаляются в порядке, обратном созданию,
-- чтобы внешние ключи не мешали (они всё равно удаляются вместе с таблицами).

DROP TABLE IF EXISTS generation_requests;
DROP TABLE IF EXISTS materials;
DROP TABLE IF EXISTS users;
