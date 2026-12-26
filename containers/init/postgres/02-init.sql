-- items: заполнение из items.json — массив пар [external_item_id, item_name].
-- docker-compose монтирует всю init-директорию в контейнер (/docker-entrypoint-initdb.d),
-- поэтому файл доступен по пути /docker-entrypoint-initdb.d/items.json. pg_read_file
-- доступен суперпользователям — init-скрипты выполняются от POSTGRES_USER (суперпользователь).
-- game_id = 1 = Standoff 2 (засеян в секции 1 01-init.sql). Цены оставляем NULL до заполнения
-- внешним ingestion — CHECK-ограничения на цены NULL-толерантны.
-- ON CONFLICT DO NOTHING делает скрипт идемпотентным.
INSERT INTO items (game_id, external_item_id, item_name)
SELECT 1,
       (elem->>0)::bigint,
       elem->>1
FROM jsonb_array_elements(pg_read_file('/docker-entrypoint-initdb.d/items.json')::jsonb) AS elem
ON CONFLICT (game_id, external_item_id) DO NOTHING;