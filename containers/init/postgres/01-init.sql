-- 1. games
CREATE TABLE IF NOT EXISTS games (
	game_id SMALLSERIAL PRIMARY KEY,
	game_name TEXT UNIQUE NOT NULL
);
INSERT INTO games (game_id, game_name) VALUES (1, 'Standoff 2') ON CONFLICT DO NOTHING;
SELECT setval(pg_get_serial_sequence('games', 'game_id'), (SELECT MAX(game_id) FROM games));

-- 2. services
CREATE TABLE IF NOT EXISTS services (
	service_id SMALLSERIAL PRIMARY KEY,
	service_name TEXT UNIQUE NOT NULL
);
INSERT INTO services (service_id, service_name) VALUES (1, 'Telegram') ON CONFLICT DO NOTHING;
INSERT INTO services (service_id, service_name) VALUES (2, 'Discord') ON CONFLICT DO NOTHING;
SELECT setval(pg_get_serial_sequence('services', 'service_id'), (SELECT MAX(service_id) FROM services));

-- 3. roles
CREATE TABLE IF NOT EXISTS roles (
	role_id SMALLSERIAL PRIMARY KEY,
	role_name TEXT UNIQUE NOT NULL,
	role_can_manage_bans BOOLEAN NOT NULL
);
INSERT INTO roles (role_id, role_name, role_can_manage_bans) VALUES (1, 'User', FALSE) ON CONFLICT DO NOTHING;
INSERT INTO roles (role_id, role_name, role_can_manage_bans) VALUES (2, 'Admin', TRUE) ON CONFLICT DO NOTHING;
SELECT setval(pg_get_serial_sequence('roles', 'role_id'), (SELECT MAX(role_id) FROM roles));

-- 4. tariffs
CREATE TABLE IF NOT EXISTS tariffs (
	tariff_id SMALLSERIAL PRIMARY KEY,
	tariff_name TEXT UNIQUE NOT NULL,
	tariff_tracking_items_limit SMALLINT NOT NULL,
	tariff_include_user_caching BOOLEAN NOT NULL,
	tariff_include_priority_notification BOOLEAN NOT NULL,
	CONSTRAINT chk_tariffs__tracking_limit_positive CHECK (tariff_tracking_items_limit > 0)
);
INSERT INTO tariffs (tariff_id, tariff_name, tariff_tracking_items_limit, tariff_include_user_caching, tariff_include_priority_notification) VALUES 
(1, 'Free', 40, FALSE, FALSE), (2, 'Premium', 60, TRUE, FALSE), (3, 'VIP', 100, TRUE, TRUE)
ON CONFLICT (tariff_name) DO NOTHING;
SELECT setval(pg_get_serial_sequence('tariffs', 'tariff_id'), (SELECT MAX(tariff_id) FROM tariffs));

-- 5. tracking_targets
-- id закреплены явно: на них ссылаются DEFAULT 1 в users и CHECK в notify_subscriptions
CREATE TABLE IF NOT EXISTS tracking_targets (
    tracking_target_id SMALLSERIAL PRIMARY KEY,
    tracking_target_name TEXT UNIQUE NOT NULL
);
INSERT INTO tracking_targets (tracking_target_id, tracking_target_name) VALUES (1, 'Monitor'), (2, 'For_sale'), (3, 'For_purchase') ON CONFLICT DO NOTHING;
SELECT setval(pg_get_serial_sequence('tracking_targets', 'tracking_target_id'), (SELECT MAX(tracking_target_id) FROM tracking_targets));

-- 6. items (RESTRICT вместо CASCADE)
CREATE TABLE IF NOT EXISTS items (
	item_id SERIAL PRIMARY KEY,
	game_id SMALLINT NOT NULL REFERENCES games (game_id) ON DELETE RESTRICT,
	external_item_id BIGINT NOT NULL,
	item_name TEXT,
	external_url TEXT,
	file_path TEXT,
	purchase_price NUMERIC(10, 2),
	sale_price NUMERIC(10, 2),
	previous_purchase_price NUMERIC(10, 2),
	previous_sale_price NUMERIC(10, 2),
	hist_min NUMERIC(10, 2),
	hist_max NUMERIC(10, 2),
	hist_min_updated TIMESTAMPTZ,
	hist_max_updated TIMESTAMPTZ,
	UNIQUE (game_id, external_item_id),
	-- NULL-толерантно: если значение NULL, условие не считается нарушенным
	CONSTRAINT chk_items__prices_non_negative CHECK (
		purchase_price >= 0 AND sale_price >= 0
		AND previous_purchase_price >= 0 AND previous_sale_price >= 0
		AND hist_min >= 0 AND hist_max >= 0
	),
	CONSTRAINT chk_items__hist_range CHECK (hist_min <= hist_max)
);
CREATE INDEX IF NOT EXISTS idx_items__item_name ON items (item_name);

-- 7. localizations
CREATE TABLE IF NOT EXISTS localizations (
	language_id SMALLSERIAL PRIMARY KEY,
	language_code TEXT UNIQUE NOT NULL,
	language_translation JSONB
);
INSERT INTO localizations (language_id, language_code, language_translation) VALUES (1, 'en', '{"switch": "Language switched to English"}') ON CONFLICT DO NOTHING;
SELECT setval(pg_get_serial_sequence('localizations', 'language_id'), (SELECT MAX(language_id) FROM localizations));

-- 8. users
CREATE TABLE IF NOT EXISTS users (
	user_id SERIAL PRIMARY KEY,
	service_id SMALLINT NOT NULL REFERENCES services (service_id) ON DELETE RESTRICT,
	external_user_id BIGINT NOT NULL,
	username TEXT,
	language_id SMALLINT NOT NULL DEFAULT 1 REFERENCES localizations (language_id) ON DELETE SET DEFAULT,
	truth_language TEXT NOT NULL,
	joined TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	tariff_id SMALLINT NOT NULL DEFAULT 1 REFERENCES tariffs (tariff_id) ON DELETE SET DEFAULT,
	role_id SMALLINT NOT NULL DEFAULT 1 REFERENCES roles (role_id) ON DELETE SET DEFAULT,
	UNIQUE (service_id, external_user_id)
);

-- 9. notify_subscriptions
CREATE TABLE IF NOT EXISTS notify_subscriptions (
	notify_subscription_id SERIAL PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users (user_id) ON DELETE CASCADE,
	item_id INTEGER NOT NULL REFERENCES items (item_id) ON DELETE RESTRICT,
	preferred_price NUMERIC(10, 2),
	tracking_target_id SMALLINT NOT NULL DEFAULT 1 REFERENCES tracking_targets (tracking_target_id) ON DELETE RESTRICT,
	UNIQUE (user_id, item_id),
	-- 2 = For_sale, 3 = For_purchase (id закреплены в seed выше): для них preferred_price обязателен;
	-- для Monitor (1) может отсутствовать. NULL-толерантно: preferred_price >= 0 проходит при NULL
	CONSTRAINT chk_notify_subscriptions__preferred_price CHECK (
		preferred_price >= 0
		AND (tracking_target_id NOT IN (2, 3) OR preferred_price IS NOT NULL)
	)
);
-- отдельного индекса на user_id нет: выборку по пользователю покрывает левый префикс UNIQUE (user_id, item_id)
CREATE INDEX IF NOT EXISTS idx_notify_subscriptions__item_id ON notify_subscriptions (item_id);

-- 10. blacklist
CREATE TABLE IF NOT EXISTS blacklist (
	user_id INTEGER PRIMARY KEY NOT NULL REFERENCES users (user_id) ON DELETE CASCADE,
	banned_by INTEGER REFERENCES users (user_id) ON DELETE SET NULL,
	ban_reason TEXT,
	banned_from TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 11. system_data
CREATE TABLE IF NOT EXISTS system_data (
	system_data_key TEXT PRIMARY KEY,
	system_data_value JSONB NOT NULL
);
