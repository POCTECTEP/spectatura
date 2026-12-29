-- 03-init.sql — SQL-функции для работы с таблицами схемы.
-- Применяется после 01-init.sql (таблицы) и 02-init.sql (сид items.json);
-- docker-entrypoint-initdb.d исполняет файлы по алфавиту: 01 -> 02 -> 03.
--
-- Соглашения:
--   * параметры префиксуются «p_», чтобы не смешиваться с именами колонок;
--   * пакетные функции принимают JSONB-массивы: '[[game_id, external_item_id, item_name], ...]';
--     структура каждого элемента проверяется, ошибка содержит номер элемента;
--   * *_register идемпотентны: при дубликате — no-op без ошибки и без сжигания
--     sequence (INSERT ... WHERE NOT EXISTS; ON CONFLICT DO NOTHING остаётся
--     страховкой от гонки);
--   * update/delete для отсутствующих строк — no-op (0 строк), без ошибки;
--     исключения из этого правила помечены в комментариях к каждой функции;
--   * функции blacklist проверяют оператора: он не должен состоять в blacklist
--     (эта проверка идёт раньше ролевых — забаненный оператор всегда получает
--     сообщение о блокировке), его роль должна иметь role_can_manage_bans =
--     true, а role_id оператора — строго выше role_id цели (user_id);
--     оператором может быть любой подходящий по роли пользователь, а не только
--     автор прошлой блокировки;
--   * действия от имени пользователя-субъекта запрещены забаненным — ошибка:
--     notify_subscriptions_register, notify_subscriptions_delete,
--     users_update_language. Исключение — users_update_username: им забаненного
--     обновлять можно. Функции управления бан-листом ограничением не связаны;
--   * ошибки RAISE EXCEPTION начинаются с имени функции и текста на русском;
--   * ограничения CHECK/UNIQUE/FK схемы не обходятся — их ошибки propagates как есть.
--

-- ============================================================================
-- blacklist
-- ============================================================================

-- blacklist_register(p_user_id, p_operator_user_id, p_ban_reason) — добавить
-- запись в blacklist. Оператор (p_operator_user_id) должен: не состоять в
-- blacklist, иметь роль с role_can_manage_bans = true и role_id строго выше
-- роли цели (p_user_id). Если цель уже в blacklist — no-op: дубликат не
-- создаётся, причина не меняется.
CREATE OR REPLACE FUNCTION blacklist_register(
    p_user_id          INTEGER,
    p_operator_user_id INTEGER,
    p_ban_reason       TEXT
)
RETURNS VOID
LANGUAGE plpgsql
AS $$
DECLARE
    v_operator_role    SMALLINT;
    v_operator_can_ban BOOLEAN;
    v_target_role      SMALLINT;
BEGIN
    SELECT u.role_id, r.role_can_manage_bans
      INTO v_operator_role, v_operator_can_ban
    FROM users u
    JOIN roles r ON r.role_id = u.role_id
    WHERE u.user_id = p_operator_user_id;
    IF v_operator_role IS NULL THEN
        RAISE EXCEPTION 'blacklist_register: оператор (user_id=%) не найден', p_operator_user_id;
    END IF;

    -- забаненный оператор не может проводить операций; проверка бана
    -- приоритетнее ролевых — забаненный всегда получает сообщение о блокировке
    IF EXISTS (SELECT 1 FROM blacklist WHERE user_id = p_operator_user_id) THEN
        RAISE EXCEPTION 'blacklist_register: оператор (user_id=%) заблокирован', p_operator_user_id;
    END IF;

    SELECT role_id INTO v_target_role
    FROM users
    WHERE user_id = p_user_id;
    IF v_target_role IS NULL THEN
        RAISE EXCEPTION 'blacklist_register: цель (user_id=%) не найдена', p_user_id;
    END IF;

    IF v_operator_role <= v_target_role THEN
        RAISE EXCEPTION 'blacklist_register: недостаточно прав — роль оператора (%) не выше роли цели (%)',
            v_operator_role, v_target_role;
    END IF;

    IF NOT v_operator_can_ban THEN
        RAISE EXCEPTION 'blacklist_register: недостаточно прав — у роли оператора (%) нет флага role_can_manage_bans',
            v_operator_role;
    END IF;

    INSERT INTO blacklist (user_id, banned_by, ban_reason)
    VALUES (p_user_id, p_operator_user_id, p_ban_reason)
    ON CONFLICT (user_id) DO NOTHING; -- уже забанен -> no-op
END;
$$;

-- blacklist_update_reason(p_user_id, p_operator_user_id, p_ban_reason) —
-- обновить причину блокировки. Проверки оператора — как в blacklist_register().
-- Если цели нет в blacklist — no-op (запись не создаётся).
CREATE OR REPLACE FUNCTION blacklist_update_reason(
    p_user_id          INTEGER,
    p_operator_user_id INTEGER,
    p_ban_reason       TEXT
)
RETURNS VOID
LANGUAGE plpgsql
AS $$
DECLARE
    v_operator_role    SMALLINT;
    v_operator_can_ban BOOLEAN;
    v_target_role      SMALLINT;
BEGIN
    SELECT u.role_id, r.role_can_manage_bans
      INTO v_operator_role, v_operator_can_ban
    FROM users u
    JOIN roles r ON r.role_id = u.role_id
    WHERE u.user_id = p_operator_user_id;
    IF v_operator_role IS NULL THEN
        RAISE EXCEPTION 'blacklist_update_reason: оператор (user_id=%) не найден', p_operator_user_id;
    END IF;

    -- забаненный оператор не может проводить операций; проверка бана
    -- приоритетнее ролевых — забаненный всегда получает сообщение о блокировке
    IF EXISTS (SELECT 1 FROM blacklist WHERE user_id = p_operator_user_id) THEN
        RAISE EXCEPTION 'blacklist_update_reason: оператор (user_id=%) заблокирован', p_operator_user_id;
    END IF;

    SELECT role_id INTO v_target_role
    FROM users
    WHERE user_id = p_user_id;
    IF v_target_role IS NULL THEN
        RAISE EXCEPTION 'blacklist_update_reason: цель (user_id=%) не найдена', p_user_id;
    END IF;

    IF v_operator_role <= v_target_role THEN
        RAISE EXCEPTION 'blacklist_update_reason: недостаточно прав — роль оператора (%) не выше роли цели (%)',
            v_operator_role, v_target_role;
    END IF;

    IF NOT v_operator_can_ban THEN
        RAISE EXCEPTION 'blacklist_update_reason: недостаточно прав — у роли оператора (%) нет флага role_can_manage_bans',
            v_operator_role;
    END IF;

    UPDATE blacklist
    SET ban_reason = p_ban_reason
    WHERE user_id = p_user_id; -- нет записи -> no-op
END;
$$;

-- blacklist_delete(p_user_id, p_operator_user_id) — удалить запись из blacklist.
-- Проверки оператора — как в blacklist_register(): он не обязан быть автором
-- блокировки, достаточно роли с role_can_manage_bans = true и role_id выше
-- роли цели. Если цели нет в blacklist — no-op.
CREATE OR REPLACE FUNCTION blacklist_delete(
    p_user_id          INTEGER,
    p_operator_user_id INTEGER
)
RETURNS VOID
LANGUAGE plpgsql
AS $$
DECLARE
    v_operator_role    SMALLINT;
    v_operator_can_ban BOOLEAN;
    v_target_role      SMALLINT;
BEGIN
    SELECT u.role_id, r.role_can_manage_bans
      INTO v_operator_role, v_operator_can_ban
    FROM users u
    JOIN roles r ON r.role_id = u.role_id
    WHERE u.user_id = p_operator_user_id;
    IF v_operator_role IS NULL THEN
        RAISE EXCEPTION 'blacklist_delete: оператор (user_id=%) не найден', p_operator_user_id;
    END IF;

    -- забаненный оператор не может проводить операций; проверка бана
    -- приоритетнее ролевых — забаненный всегда получает сообщение о блокировке
    IF EXISTS (SELECT 1 FROM blacklist WHERE user_id = p_operator_user_id) THEN
        RAISE EXCEPTION 'blacklist_delete: оператор (user_id=%) заблокирован', p_operator_user_id;
    END IF;

    SELECT role_id INTO v_target_role
    FROM users
    WHERE user_id = p_user_id;
    IF v_target_role IS NULL THEN
        RAISE EXCEPTION 'blacklist_delete: цель (user_id=%) не найдена', p_user_id;
    END IF;

    IF v_operator_role <= v_target_role THEN
        RAISE EXCEPTION 'blacklist_delete: недостаточно прав — роль оператора (%) не выше роли цели (%)',
            v_operator_role, v_target_role;
    END IF;

    IF NOT v_operator_can_ban THEN
        RAISE EXCEPTION 'blacklist_delete: недостаточно прав — у роли оператора (%) нет флага role_can_manage_bans',
            v_operator_role;
    END IF;

    DELETE FROM blacklist
    WHERE user_id = p_user_id; -- нет записи -> no-op
END;
$$;

-- blacklist_get_users(p_operator_user_id) -> JSONB — забаненные по сервисам:
-- {"<service_id>": [<external_user_id>, ...], ...}; сервисы без банов в объект
-- не попадают. Оператор проверяется на право чтения (существует, не забанен,
-- роль с role_can_manage_bans); в выборке не участвует.
CREATE OR REPLACE FUNCTION blacklist_get_users(p_operator_user_id INTEGER)
RETURNS JSONB
LANGUAGE plpgsql
AS $$
DECLARE
    v_operator_role    SMALLINT;
    v_operator_can_ban BOOLEAN;
BEGIN
    SELECT u.role_id, r.role_can_manage_bans
      INTO v_operator_role, v_operator_can_ban
    FROM users u
    JOIN roles r ON r.role_id = u.role_id
    WHERE u.user_id = p_operator_user_id;
    IF v_operator_role IS NULL THEN
        RAISE EXCEPTION 'blacklist_get_users: оператор (user_id=%) не найден', p_operator_user_id;
    END IF;

    -- забаненный оператор не может проводить операций; проверка бана
    -- приоритетнее ролевых — забаненный всегда получает сообщение о блокировке
    IF EXISTS (SELECT 1 FROM blacklist WHERE user_id = p_operator_user_id) THEN
        RAISE EXCEPTION 'blacklist_get_users: оператор (user_id=%) заблокирован', p_operator_user_id;
    END IF;

    IF NOT v_operator_can_ban THEN
        RAISE EXCEPTION 'blacklist_get_users: недостаточно прав — у роли оператора (%) нет флага role_can_manage_bans',
            v_operator_role;
    END IF;

    RETURN COALESCE((
        SELECT jsonb_object_agg(t.service_id::text, t.ids)
        FROM (
            SELECT us.service_id,
                   jsonb_agg(us.external_user_id ORDER BY us.external_user_id) AS ids
            FROM blacklist b
            JOIN users us ON us.user_id = b.user_id
            GROUP BY us.service_id
        ) t
    ), '{}'::jsonb);
END;
$$;

-- blacklist_get_users_by_service(p_operator_user_id, p_service_id) -> BIGINT[] —
-- external_user_id всех забаненных пользователей сервиса (сортировка по
-- возрастанию). Оператор проверяется на право чтения — как в
-- blacklist_get_users (существует, не забанен, роль с role_can_manage_bans).
CREATE OR REPLACE FUNCTION blacklist_get_users_by_service(
    p_operator_user_id INTEGER,
    p_service_id       SMALLINT
)
RETURNS BIGINT[]
LANGUAGE plpgsql
AS $$
DECLARE
    v_operator_role    SMALLINT;
    v_operator_can_ban BOOLEAN;
    v_ids              BIGINT[];
BEGIN
    SELECT u.role_id, r.role_can_manage_bans
      INTO v_operator_role, v_operator_can_ban
    FROM users u
    JOIN roles r ON r.role_id = u.role_id
    WHERE u.user_id = p_operator_user_id;
    IF v_operator_role IS NULL THEN
        RAISE EXCEPTION 'blacklist_get_users_by_service: оператор (user_id=%) не найден', p_operator_user_id;
    END IF;

    -- забаненный оператор не может проводить операций; проверка бана
    -- приоритетнее ролевых — забаненный всегда получает сообщение о блокировке
    IF EXISTS (SELECT 1 FROM blacklist WHERE user_id = p_operator_user_id) THEN
        RAISE EXCEPTION 'blacklist_get_users_by_service: оператор (user_id=%) заблокирован', p_operator_user_id;
    END IF;

    IF NOT v_operator_can_ban THEN
        RAISE EXCEPTION 'blacklist_get_users_by_service: недостаточно прав — у роли оператора (%) нет флага role_can_manage_bans',
            v_operator_role;
    END IF;

    SELECT ARRAY(
        SELECT us.external_user_id
        FROM blacklist b
        JOIN users us ON us.user_id = b.user_id
        WHERE us.service_id = p_service_id
        ORDER BY us.external_user_id
    ) INTO v_ids;

    RETURN v_ids;
END;
$$;

-- ============================================================================
-- games
-- ============================================================================

-- games_register(p_game_name) — добавить игру. Дубликат имени — no-op.
CREATE OR REPLACE FUNCTION games_register(p_game_name TEXT)
RETURNS VOID
LANGUAGE sql
AS $$
    -- дубликат не сжигает sequence; ON CONFLICT — страховка от гонки
    INSERT INTO games (game_name)
    SELECT p_game_name
    WHERE NOT EXISTS (SELECT 1 FROM games WHERE game_name = p_game_name)
    ON CONFLICT (game_name) DO NOTHING;
$$;

-- games_delete(p_game_id) — удалить игру. Нет игры — no-op.
-- Игры с предметами удалить нельзя: items.game_id FK RESTRICT (ошибка propagates).
CREATE OR REPLACE FUNCTION games_delete(p_game_id INTEGER)
RETURNS VOID
LANGUAGE sql
AS $$
    DELETE FROM games
    WHERE game_id = p_game_id;
$$;

-- games_update_name(p_game_id, p_game_name) — переименовать игру.
-- Нет игры — no-op. Занятое имя — ошибка UNIQUE (propagates).
CREATE OR REPLACE FUNCTION games_update_name(p_game_id INTEGER, p_game_name TEXT)
RETURNS VOID
LANGUAGE sql
AS $$
    UPDATE games
    SET game_name = p_game_name
    WHERE game_id = p_game_id;
$$;

-- ============================================================================
-- items
-- ============================================================================

-- items_register(p_items JSONB) — добавить предметы:
-- '[[game_id, external_item_id, item_name], ...]'.
-- Дубликаты (game_id, external_item_id) — no-op. item_name может быть null.
CREATE OR REPLACE FUNCTION items_register(p_items JSONB)
RETURNS VOID
LANGUAGE plpgsql
AS $$
DECLARE
    v_elem JSONB;
    v_ord  BIGINT;
BEGIN
    IF p_items IS NULL OR jsonb_typeof(p_items) <> 'array' THEN
        RAISE EXCEPTION 'items_register: ожидается JSON-массив предметов';
    END IF;

    FOR v_elem, v_ord IN
        SELECT elem, ord
        FROM jsonb_array_elements(p_items) WITH ORDINALITY AS t(elem, ord)
    LOOP
        IF jsonb_typeof(v_elem) <> 'array' THEN
            RAISE EXCEPTION 'items_register: элемент #% — должен быть массивом [game_id, external_item_id, item_name]',
                v_ord;
        ELSIF jsonb_array_length(v_elem) <> 3 THEN
            RAISE EXCEPTION 'items_register: элемент #% — неверное число элементов, ожидалось 3',
                v_ord;
        END IF;
    END LOOP;

    -- дубликат не сжигает sequence; ON CONFLICT — страховка от гонки
    INSERT INTO items (game_id, external_item_id, item_name)
    SELECT (elem->>0)::SMALLINT,
           (elem->>1)::BIGINT,
           elem->>2
    FROM jsonb_array_elements(p_items) AS elem
    WHERE NOT EXISTS (SELECT 1 FROM items i
                      WHERE i.game_id = (elem->>0)::SMALLINT
                        AND i.external_item_id = (elem->>1)::BIGINT)
    ON CONFLICT (game_id, external_item_id) DO NOTHING;
END;
$$;

-- items_simple_register(p_items JSONB) — добавить предметы без имён:
-- '[[game_id, external_item_id], ...]' (item_name остаётся NULL —
-- для последующей ручной идентификации). Дубликаты — no-op.
CREATE OR REPLACE FUNCTION items_simple_register(p_items JSONB)
RETURNS VOID
LANGUAGE plpgsql
AS $$
DECLARE
    v_elem JSONB;
    v_ord  BIGINT;
BEGIN
    IF p_items IS NULL OR jsonb_typeof(p_items) <> 'array' THEN
        RAISE EXCEPTION 'items_simple_register: ожидается JSON-массив пар [game_id, external_item_id]';
    END IF;

    FOR v_elem, v_ord IN
        SELECT elem, ord
        FROM jsonb_array_elements(p_items) WITH ORDINALITY AS t(elem, ord)
    LOOP
        IF jsonb_typeof(v_elem) <> 'array' THEN
            RAISE EXCEPTION 'items_simple_register: элемент #% — должен быть массивом [game_id, external_item_id]',
                v_ord;
        ELSIF jsonb_array_length(v_elem) <> 2 THEN
            RAISE EXCEPTION 'items_simple_register: элемент #% — неверное число элементов, ожидалось 2',
                v_ord;
        END IF;
    END LOOP;

    -- дубликат не сжигает sequence; ON CONFLICT — страховка от гонки
    INSERT INTO items (game_id, external_item_id)
    SELECT (elem->>0)::SMALLINT,
           (elem->>1)::BIGINT
    FROM jsonb_array_elements(p_items) AS elem
    WHERE NOT EXISTS (SELECT 1 FROM items i
                      WHERE i.game_id = (elem->>0)::SMALLINT
                        AND i.external_item_id = (elem->>1)::BIGINT)
    ON CONFLICT (game_id, external_item_id) DO NOTHING;
END;
$$;

-- items_delete(p_item_ids JSONB) — удалить предметы: '[item_id, ...]'.
-- Нет id — no-op. Предметы, на которые есть подписки, удалить нельзя:
-- notify_subscriptions.item_id FK RESTRICT (ошибка propagates).
CREATE OR REPLACE FUNCTION items_delete(p_item_ids JSONB)
RETURNS VOID
LANGUAGE plpgsql
AS $$
DECLARE
    v_elem JSONB;
    v_ord  BIGINT;
    v_ids  INTEGER[];
BEGIN
    IF p_item_ids IS NULL OR jsonb_typeof(p_item_ids) <> 'array' THEN
        RAISE EXCEPTION 'items_delete: ожидается JSON-массив item_id';
    END IF;

    FOR v_elem, v_ord IN
        SELECT elem, ord
        FROM jsonb_array_elements(p_item_ids) WITH ORDINALITY AS t(elem, ord)
    LOOP
        IF jsonb_typeof(v_elem) NOT IN ('number', 'string') THEN
            RAISE EXCEPTION 'items_delete: элемент #% — должен быть целым числом (item_id)', v_ord;
        END IF;
    END LOOP;

    SELECT ARRAY_AGG((elem #>> '{}')::INTEGER)
    INTO v_ids
    FROM jsonb_array_elements(p_item_ids) AS elem;

    DELETE FROM items
    WHERE item_id = ANY(v_ids);
END;
$$;

-- items_update_stats(p_items JSONB) — обновить цены предметов:
-- '[[game_id, external_item_id, purchase_price, sale_price], ...]'.
-- Текущие purchase_price/sale_price переносятся в previous_purchase_price/
-- previous_sale_price, на их место записываются переданные значения.
-- Нет предмета — no-op для него. Отрицательные цены — ошибка CHECK
-- chk_items__prices_non_negative (propagates). Цены могут быть null.
CREATE OR REPLACE FUNCTION items_update_stats(p_items JSONB)
RETURNS VOID
LANGUAGE plpgsql
AS $$
DECLARE
    v_elem JSONB;
    v_ord  BIGINT;
BEGIN
    IF p_items IS NULL OR jsonb_typeof(p_items) <> 'array' THEN
        RAISE EXCEPTION 'items_update_stats: ожидается JSON-массив';
    END IF;

    FOR v_elem, v_ord IN
        SELECT elem, ord
        FROM jsonb_array_elements(p_items) WITH ORDINALITY AS t(elem, ord)
    LOOP
        IF jsonb_typeof(v_elem) <> 'array' THEN
            RAISE EXCEPTION 'items_update_stats: элемент #% — должен быть массивом [game_id, external_item_id, purchase_price, sale_price]',
                v_ord;
        ELSIF jsonb_array_length(v_elem) <> 4 THEN
            RAISE EXCEPTION 'items_update_stats: элемент #% — неверное число элементов, ожидалось 4',
                v_ord;
        END IF;
    END LOOP;

    WITH input AS (
        SELECT (elem->>0)::SMALLINT AS game_id,
               (elem->>1)::BIGINT   AS external_item_id,
               (elem->>2)::NUMERIC  AS purchase_price,
               (elem->>3)::NUMERIC  AS sale_price
        FROM jsonb_array_elements(p_items) AS elem
    )
    UPDATE items i
    SET previous_purchase_price = i.purchase_price,
        previous_sale_price     = i.sale_price,
        purchase_price          = input.purchase_price,
        sale_price              = input.sale_price
    FROM input
    WHERE i.game_id           = input.game_id
      AND i.external_item_id  = input.external_item_id;
END;
$$;

-- items_update_hist_min(p_items JSONB) — обновить исторический минимум:
-- '[[game_id, external_item_id, hist_min, hist_min_updated], ...]'.
-- hist_min_updated передаётся как строка ISO 8601 (или null).
-- Нет предмета — no-op. hist_min > hist_max — ошибка CHECK chk_items__hist_range
-- (propagates).
CREATE OR REPLACE FUNCTION items_update_hist_min(p_items JSONB)
RETURNS VOID
LANGUAGE plpgsql
AS $$
DECLARE
    v_elem JSONB;
    v_ord  BIGINT;
BEGIN
    IF p_items IS NULL OR jsonb_typeof(p_items) <> 'array' THEN
        RAISE EXCEPTION 'items_update_hist_min: ожидается JSON-массив';
    END IF;

    FOR v_elem, v_ord IN
        SELECT elem, ord
        FROM jsonb_array_elements(p_items) WITH ORDINALITY AS t(elem, ord)
    LOOP
        IF jsonb_typeof(v_elem) <> 'array' THEN
            RAISE EXCEPTION 'items_update_hist_min: элемент #% — должен быть массивом [game_id, external_item_id, hist_min, hist_min_updated]',
                v_ord;
        ELSIF jsonb_array_length(v_elem) <> 4 THEN
            RAISE EXCEPTION 'items_update_hist_min: элемент #% — неверное число элементов, ожидалось 4',
                v_ord;
        END IF;
    END LOOP;

    WITH input AS (
        SELECT (elem->>0)::SMALLINT    AS game_id,
               (elem->>1)::BIGINT      AS external_item_id,
               (elem->>2)::NUMERIC     AS hist_min,
               (elem->>3)::TIMESTAMPTZ AS hist_min_updated
        FROM jsonb_array_elements(p_items) AS elem
    )
    UPDATE items i
    SET hist_min         = input.hist_min,
        hist_min_updated = input.hist_min_updated
    FROM input
    WHERE i.game_id          = input.game_id
      AND i.external_item_id = input.external_item_id;
END;
$$;

-- items_update_hist_max(p_items JSONB) — обновить исторический максимум:
-- '[[game_id, external_item_id, hist_max, hist_max_updated], ...]'.
-- (В ТЗ название продублировано с hist_min; по описанию «обновить исторический
-- максимум» это отдельная функция.) Нет предмета — no-op.
-- hist_max < hist_min — ошибка CHECK chk_items__hist_range (propagates).
CREATE OR REPLACE FUNCTION items_update_hist_max(p_items JSONB)
RETURNS VOID
LANGUAGE plpgsql
AS $$
DECLARE
    v_elem JSONB;
    v_ord  BIGINT;
BEGIN
    IF p_items IS NULL OR jsonb_typeof(p_items) <> 'array' THEN
        RAISE EXCEPTION 'items_update_hist_max: ожидается JSON-массив';
    END IF;

    FOR v_elem, v_ord IN
        SELECT elem, ord
        FROM jsonb_array_elements(p_items) WITH ORDINALITY AS t(elem, ord)
    LOOP
        IF jsonb_typeof(v_elem) <> 'array' THEN
            RAISE EXCEPTION 'items_update_hist_max: элемент #% — должен быть массивом [game_id, external_item_id, hist_max, hist_max_updated]',
                v_ord;
        ELSIF jsonb_array_length(v_elem) <> 4 THEN
            RAISE EXCEPTION 'items_update_hist_max: элемент #% — неверное число элементов, ожидалось 4',
                v_ord;
        END IF;
    END LOOP;

    WITH input AS (
        SELECT (elem->>0)::SMALLINT    AS game_id,
               (elem->>1)::BIGINT      AS external_item_id,
               (elem->>2)::NUMERIC     AS hist_max,
               (elem->>3)::TIMESTAMPTZ AS hist_max_updated
        FROM jsonb_array_elements(p_items) AS elem
    )
    UPDATE items i
    SET hist_max         = input.hist_max,
        hist_max_updated = input.hist_max_updated
    FROM input
    WHERE i.game_id          = input.game_id
      AND i.external_item_id = input.external_item_id;
END;
$$;

-- items_identify_external(p_items JSONB) -> INTEGER[] — идентифицировать
-- предметы по парам (game_id, external_item_id): '[[game_id, external_item_id], ...]'.
-- Возвращает item_id в том же порядке, что и вход; для ненайденных пар — NULL
-- (позиции сохраняются). Пустой вход — пустой массив.
CREATE OR REPLACE FUNCTION items_identify_external(p_items JSONB)
RETURNS INTEGER[]
LANGUAGE plpgsql
AS $$
DECLARE
    v_elem   JSONB;
    v_ord    BIGINT;
    v_result INTEGER[];
BEGIN
    IF p_items IS NULL OR jsonb_typeof(p_items) <> 'array' THEN
        RAISE EXCEPTION 'items_identify_external: ожидается JSON-массив пар [game_id, external_item_id]';
    END IF;

    FOR v_elem, v_ord IN
        SELECT elem, ord
        FROM jsonb_array_elements(p_items) WITH ORDINALITY AS t(elem, ord)
    LOOP
        IF jsonb_typeof(v_elem) <> 'array' THEN
            RAISE EXCEPTION 'items_identify_external: элемент #% — должен быть массивом [game_id, external_item_id]',
                v_ord;
        ELSIF jsonb_array_length(v_elem) <> 2 THEN
            RAISE EXCEPTION 'items_identify_external: элемент #% — неверное число элементов, ожидалось 2',
                v_ord;
        END IF;
    END LOOP;

    SELECT ARRAY(
        SELECT t.item_id
        FROM jsonb_array_elements(p_items) WITH ORDINALITY AS x(elem, ord)
        LEFT JOIN items t
               ON t.game_id          = (x.elem->>0)::SMALLINT
              AND t.external_item_id = (x.elem->>1)::BIGINT
        ORDER BY x.ord
    )
    INTO v_result;

    RETURN v_result;
END;
$$;

-- items_get_by_name(p_item_name) -> JSONB — идентификаторы и статистика
-- предметов по имени: [[item_id, purchase_price, sale_price, purchases_count,
-- sales_count], ...] (сортировка по item_id); имя может встречаться у нескольких
-- предметов — возвращаются все совпадения. Поиск мягкий: с обеих сторон имя
-- приводится к нижнему регистру и из него удаляются кавычки (" ' « »).
-- purchases_count/sales_count — число подписок на предмет (tracking_target_id
-- 3 = Purchase, 2 = Sale).
CREATE OR REPLACE FUNCTION items_get_by_name(p_item_name TEXT)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    WITH norm AS (
        SELECT translate(lower(p_item_name), '"''«»', '') AS item_name
    )
    SELECT COALESCE((
        SELECT jsonb_agg(
               jsonb_build_array(item.item_id, item.purchase_price, item.sale_price,
                                 item.purchases_count, item.sales_count)
               ORDER BY item.item_id)
        FROM (
            SELECT i.item_id,
                   i.purchase_price,
                   i.sale_price,
                   (SELECT count(*) FROM notify_subscriptions ns
                     WHERE ns.item_id = i.item_id AND ns.tracking_target_id = 3) AS purchases_count,
                   (SELECT count(*) FROM notify_subscriptions ns
                     WHERE ns.item_id = i.item_id AND ns.tracking_target_id = 2) AS sales_count
            FROM items i
            CROSS JOIN norm n
            WHERE translate(lower(i.item_name), '"''«»', '') = n.item_name
        ) item
    ), '[]'::jsonb);
$$;

-- ============================================================================
-- languages
-- ============================================================================

-- languages_register(p_language_code, p_language_translation JSONB) — добавить
-- язык. Дубликат кода — no-op (перевод не перезаписывается; для этого есть
-- languages_update_translation).
CREATE OR REPLACE FUNCTION languages_register(p_language_code TEXT, p_language_translation JSONB)
RETURNS VOID
LANGUAGE sql
AS $$
    -- дубликат не сжигает sequence; ON CONFLICT — страховка от гонки
    INSERT INTO languages (language_code, language_translation)
    SELECT p_language_code, p_language_translation
    WHERE NOT EXISTS (SELECT 1 FROM languages WHERE language_code = p_language_code)
    ON CONFLICT (language_code) DO NOTHING;
$$;

-- languages_simple_register(p_language_code) — добавить язык без перевода
-- (translation NULL — для последующего ручного перевода). Дубликат кода — no-op.
CREATE OR REPLACE FUNCTION languages_simple_register(p_language_code TEXT)
RETURNS VOID
LANGUAGE sql
AS $$
    -- дубликат не сжигает sequence; ON CONFLICT — страховка от гонки
    INSERT INTO languages (language_code, language_translation)
    SELECT p_language_code, NULL
    WHERE NOT EXISTS (SELECT 1 FROM languages WHERE language_code = p_language_code)
    ON CONFLICT (language_code) DO NOTHING;
$$;

-- languages_update_translation(p_language_id, p_language_translation JSONB) —
-- обновить перевод. Нет языка — no-op.
CREATE OR REPLACE FUNCTION languages_update_translation(p_language_id INTEGER, p_language_translation JSONB)
RETURNS VOID
LANGUAGE sql
AS $$
    UPDATE languages
    SET language_translation = p_language_translation
    WHERE language_id = p_language_id;
$$;

-- languages_delete(p_language_id) — удалить язык. Нет языка — no-op.
-- users.language_id FK ON DELETE SET DEFAULT: удаление языка по умолчанию (id=1),
-- на которого ссылаются пользователи, приведёт к ошибке FK (propagates).
CREATE OR REPLACE FUNCTION languages_delete(p_language_id INTEGER)
RETURNS VOID
LANGUAGE sql
AS $$
    DELETE FROM languages
    WHERE language_id = p_language_id;
$$;

-- languages_get_available() -> TEXT[] — массив кодов всех языков, у которых
-- перевод задан (language_translation IS NOT NULL). Языки без перевода
-- (например, добавленные через languages_simple_register) в список не попадают.
-- Порядок — по language_code. Нет подходящих языков — пустой массив.
CREATE OR REPLACE FUNCTION languages_get_available()
RETURNS TEXT[]
LANGUAGE sql
STABLE
AS $$
    SELECT ARRAY(
        SELECT language_code
        FROM languages
        WHERE language_translation IS NOT NULL
        ORDER BY language_code
    );
$$;

-- ============================================================================
-- notify_subscriptions
-- ============================================================================

-- notify_subscriptions_register(p_service_id, p_external_user_id, p_game_id,
--                              p_external_item_id, p_tracking_target_id,
--                              p_preferred_price) -> TEXT
-- 1. Находит user_id по (service_id, external_user_id) и item_id по
--    (game_id, external_item_id); если кто-то не найден — ошибка.
--    Если user_id в blacklist — ошибка: забаненному подписки не оформляем.
-- 2. tracking_target_id = 1 (Monitor): preferred_price принудительно NULL.
--    tracking_target_id 2/3 (Sale/Purchase): preferred_price обязателен,
--    иначе ошибка (см. также CHECK chk_notify_subscriptions__preferred_price).
-- 3. Upsert: если подписка (user_id, item_id) уже есть — перезаписать
--    tracking_target_id и preferred_price; иначе вставить новую.
-- 4. Лимит тарифа (tariffs.tariff_tracking_items_limit) проверяется только при
--    вставке НОВОЙ подписки (перезапись счётчик не увеличивает). Если лимит
--    достигнут — запись всё равно создаётся, но транзакционно удаляется самая
--    старая подписка пользователя (минимальный notify_subscription_id),
--    независимо от предмета.
-- Возврат: при ПЕРЕЗАПИСИ существующей подписки — item_name предмета;
-- при новой вставке — NULL («ничего не возвращать»).
CREATE OR REPLACE FUNCTION notify_subscriptions_register(
    p_service_id         INTEGER,
    p_external_user_id   BIGINT,
    p_game_id            INTEGER,
    p_external_item_id   BIGINT,
    p_tracking_target_id INTEGER,
    p_preferred_price    NUMERIC
)
RETURNS TEXT
LANGUAGE plpgsql
AS $$
DECLARE
    v_user_id    INTEGER;
    v_item_id    INTEGER;
    v_item_name  TEXT;
    v_limit      SMALLINT;
    v_count      INTEGER;
    v_was_insert BOOLEAN;
BEGIN
    SELECT user_id INTO v_user_id
    FROM users
    WHERE service_id = p_service_id
      AND external_user_id = p_external_user_id;
    IF v_user_id IS NULL THEN
        RAISE EXCEPTION 'notify_subscriptions_register: пользователь (service_id=%, external_user_id=%) не найден',
            p_service_id, p_external_user_id;
    END IF;

    -- забаненному подписки не оформляем (исключение — users_update_username)
    IF EXISTS (SELECT 1 FROM blacklist WHERE user_id = v_user_id) THEN
        RAISE EXCEPTION 'notify_subscriptions_register: пользователь (user_id=%) заблокирован', v_user_id;
    END IF;

    SELECT item_id, item_name INTO v_item_id, v_item_name
    FROM items
    WHERE game_id = p_game_id
      AND external_item_id = p_external_item_id;
    IF v_item_id IS NULL THEN
        RAISE EXCEPTION 'notify_subscriptions_register: предмет (game_id=%, external_item_id=%) не найден',
            p_game_id, p_external_item_id;
    END IF;

    IF p_tracking_target_id = 1 THEN
        p_preferred_price := NULL;
    ELSIF p_tracking_target_id IN (2, 3) AND p_preferred_price IS NULL THEN
        RAISE EXCEPTION 'notify_subscriptions_register: preferred_price обязателен для tracking_target_id % (Sale/Purchase)',
            p_tracking_target_id;
    END IF;

    -- xmax = 0 отличает fresh-вставку от обновления по конфликту
    INSERT INTO notify_subscriptions (user_id, item_id, tracking_target_id, preferred_price)
    VALUES (v_user_id, v_item_id, p_tracking_target_id, p_preferred_price)
    ON CONFLICT (user_id, item_id) DO UPDATE
        SET tracking_target_id = EXCLUDED.tracking_target_id,
            preferred_price    = EXCLUDED.preferred_price
    RETURNING (xmax = 0)
    INTO v_was_insert;

    IF NOT v_was_insert THEN
        RETURN v_item_name; -- перезаписали существующую подписку
    END IF;

    SELECT t.tariff_tracking_items_limit INTO v_limit
    FROM users u
    JOIN tariffs t ON t.tariff_id = u.tariff_id
    WHERE u.user_id = v_user_id;

    SELECT count(*) INTO v_count
    FROM notify_subscriptions
    WHERE user_id = v_user_id;

    IF v_count > v_limit THEN
        DELETE FROM notify_subscriptions
        WHERE notify_subscription_id = (
            SELECT notify_subscription_id
            FROM notify_subscriptions
            WHERE user_id = v_user_id
            ORDER BY notify_subscription_id
            LIMIT 1
        );
    END IF;

    RETURN NULL; -- новая вставка: ничего не перезаписывалось
END;
$$;

-- notify_subscriptions_delete(p_service_id, p_external_user_id, p_game_id,
--                             p_external_item_id) — удалить подписку.
-- Пользователь или предмет не найдены — no-op (удалять нечего).
-- Пользователь в blacklist — ошибка: забаненному подписки не удаляем.
CREATE OR REPLACE FUNCTION notify_subscriptions_delete(
    p_service_id       INTEGER,
    p_external_user_id BIGINT,
    p_game_id          INTEGER,
    p_external_item_id BIGINT
)
RETURNS VOID
LANGUAGE plpgsql
AS $$
DECLARE
    v_user_id INTEGER;
    v_item_id INTEGER;
BEGIN
    SELECT user_id INTO v_user_id
    FROM users
    WHERE service_id = p_service_id
      AND external_user_id = p_external_user_id;

    -- забаненному подписки не удаляем (исключение — users_update_username)
    IF v_user_id IS NOT NULL
       AND EXISTS (SELECT 1 FROM blacklist WHERE user_id = v_user_id) THEN
        RAISE EXCEPTION 'notify_subscriptions_delete: пользователь (user_id=%) заблокирован', v_user_id;
    END IF;

    SELECT item_id INTO v_item_id
    FROM items
    WHERE game_id = p_game_id
      AND external_item_id = p_external_item_id;

    IF v_user_id IS NULL OR v_item_id IS NULL THEN
        RETURN;
    END IF;

    DELETE FROM notify_subscriptions
    WHERE user_id = v_user_id
      AND item_id = v_item_id;
END;
$$;

-- ============================================================================
-- roles
-- ============================================================================

-- roles_register(p_role_name, p_role_can_manage_bans) — добавить роль.
-- Дубликат имени — no-op.
CREATE OR REPLACE FUNCTION roles_register(p_role_name TEXT, p_role_can_manage_bans BOOLEAN)
RETURNS VOID
LANGUAGE sql
AS $$
    -- дубликат не сжигает sequence; ON CONFLICT — страховка от гонки
    INSERT INTO roles (role_name, role_can_manage_bans)
    SELECT p_role_name, p_role_can_manage_bans
    WHERE NOT EXISTS (SELECT 1 FROM roles WHERE role_name = p_role_name)
    ON CONFLICT (role_name) DO NOTHING;
$$;

-- roles_delete(p_role_id) — удалить роль. Нет роли — no-op.
-- users.role_id FK ON DELETE SET DEFAULT: удаление роли по умолчанию (id=1),
-- на которую ссылаются пользователи, приведёт к ошибке FK (propagates).
CREATE OR REPLACE FUNCTION roles_delete(p_role_id INTEGER)
RETURNS VOID
LANGUAGE sql
AS $$
    DELETE FROM roles
    WHERE role_id = p_role_id;
$$;

-- ============================================================================
-- services
-- ============================================================================

-- services_register(p_service_name) — добавить сервис. Дубликат — no-op.
CREATE OR REPLACE FUNCTION services_register(p_service_name TEXT)
RETURNS VOID
LANGUAGE sql
AS $$
    -- дубликат не сжигает sequence; ON CONFLICT — страховка от гонки
    INSERT INTO services (service_name)
    SELECT p_service_name
    WHERE NOT EXISTS (SELECT 1 FROM services WHERE service_name = p_service_name)
    ON CONFLICT (service_name) DO NOTHING;
$$;

-- services_delete(p_service_id) — удалить сервис. Нет сервиса — no-op.
-- Сервисы с пользователями удалить нельзя: users.service_id FK RESTRICT
-- (ошибка propagates).
CREATE OR REPLACE FUNCTION services_delete(p_service_id INTEGER)
RETURNS VOID
LANGUAGE sql
AS $$
    DELETE FROM services
    WHERE service_id = p_service_id;
$$;

-- ============================================================================
-- system_data
-- ============================================================================

-- system_data_write(p_system_data_key, p_system_data_value JSONB) — записать
-- значение (upsert: существующий ключ перезаписывается).
CREATE OR REPLACE FUNCTION system_data_write(p_system_data_key TEXT, p_system_data_value JSONB)
RETURNS VOID
LANGUAGE sql
AS $$
    INSERT INTO system_data (system_data_key, system_data_value)
    VALUES (p_system_data_key, p_system_data_value)
    ON CONFLICT (system_data_key)
    DO UPDATE SET system_data_value = EXCLUDED.system_data_value;
$$;

-- system_data_read(p_system_data_key) -> JSONB — прочитать значение.
-- Ключ не найден — NULL.
CREATE OR REPLACE FUNCTION system_data_read(p_system_data_key TEXT)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    SELECT system_data_value
    FROM system_data
    WHERE system_data_key = p_system_data_key;
$$;

-- system_data_delete(p_system_data_key) — удалить запись. Нет ключа — no-op.
CREATE OR REPLACE FUNCTION system_data_delete(p_system_data_key TEXT)
RETURNS VOID
LANGUAGE sql
AS $$
    DELETE FROM system_data
    WHERE system_data_key = p_system_data_key;
$$;

-- ============================================================================
-- tariffs
-- ============================================================================

-- tariffs_register(p_tariff_name, p_tariff_tracking_items_limit,
--                  p_tariff_include_user_caching,
--                  p_tariff_include_priority_notification) — добавить тариф.
-- Дубликат имени — no-op. limit <= 0 — ошибка CHECK
-- chk_tariffs__tracking_limit_positive (propagates).
-- (В ТЗ для этой функции опечатка «в таблицу system_data» — запись идёт в tariffs.)
CREATE OR REPLACE FUNCTION tariffs_register(
    p_tariff_name                      TEXT,
    p_tariff_tracking_items_limit      INTEGER,
    p_tariff_include_user_caching      BOOLEAN,
    p_tariff_include_priority_notification BOOLEAN
)
RETURNS VOID
LANGUAGE sql
AS $$
    -- дубликат не сжигает sequence; ON CONFLICT — страховка от гонки
    INSERT INTO tariffs (tariff_name, tariff_tracking_items_limit,
                         tariff_include_user_caching, tariff_include_priority_notification)
    SELECT p_tariff_name, p_tariff_tracking_items_limit,
           p_tariff_include_user_caching, p_tariff_include_priority_notification
    WHERE NOT EXISTS (SELECT 1 FROM tariffs WHERE tariff_name = p_tariff_name)
    ON CONFLICT (tariff_name) DO NOTHING;
$$;

-- tariffs_get_tracking_items_limit(p_tariff_id) -> INTEGER — лимит предметов
-- по тарифу. Тариф не найден — NULL.
CREATE OR REPLACE FUNCTION tariffs_get_tracking_items_limit(p_tariff_id INTEGER)
RETURNS INTEGER
LANGUAGE sql
STABLE
AS $$
    SELECT tariff_tracking_items_limit::INTEGER
    FROM tariffs
    WHERE tariff_id = p_tariff_id;
$$;

-- tariffs_get_whole_info(p_tariff_id) -> JSONB — полная информация о тарифе:
-- {"tariff_tracking_items_limit": N, "tariff_include_user_caching": bool,
--  "tariff_include_priority_notification": bool}. Тариф не найден — NULL.
CREATE OR REPLACE FUNCTION tariffs_get_whole_info(p_tariff_id INTEGER)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    SELECT jsonb_build_object(
        'tariff_tracking_items_limit',        tariff_tracking_items_limit,
        'tariff_include_user_caching',        tariff_include_user_caching,
        'tariff_include_priority_notification', tariff_include_priority_notification)
    FROM tariffs
    WHERE tariff_id = p_tariff_id;
$$;

-- tariffs_update_name(p_tariff_id, p_tariff_name) — переименовать тариф.
-- Нет тарифа — no-op. Занятое имя — ошибка UNIQUE (propagates).
CREATE OR REPLACE FUNCTION tariffs_update_name(p_tariff_id INTEGER, p_tariff_name TEXT)
RETURNS VOID
LANGUAGE sql
AS $$
    UPDATE tariffs
    SET tariff_name = p_tariff_name
    WHERE tariff_id = p_tariff_id;
$$;

-- tariffs_delete(p_tariff_id) — удалить тариф. Нет тарифа — no-op.
-- users.tariff_id FK ON DELETE SET DEFAULT: удаление тарифа по умолчанию (id=1),
-- на который ссылаются пользователи, приведёт к ошибке FK (propagates).
CREATE OR REPLACE FUNCTION tariffs_delete(p_tariff_id INTEGER)
RETURNS VOID
LANGUAGE sql
AS $$
    DELETE FROM tariffs
    WHERE tariff_id = p_tariff_id;
$$;

-- ============================================================================
-- tracking_targets
-- ============================================================================

-- tracking_targets_register(p_tracking_target_name) — добавить цель отслеживания.
-- Дубликат имени — no-op.
CREATE OR REPLACE FUNCTION tracking_targets_register(p_tracking_target_name TEXT)
RETURNS VOID
LANGUAGE sql
AS $$
    -- дубликат не сжигает sequence; ON CONFLICT — страховка от гонки
    INSERT INTO tracking_targets (tracking_target_name)
    SELECT p_tracking_target_name
    WHERE NOT EXISTS (SELECT 1 FROM tracking_targets WHERE tracking_target_name = p_tracking_target_name)
    ON CONFLICT (tracking_target_name) DO NOTHING;
$$;

-- tracking_targets_update_name(p_tracking_target_id, p_tracking_target_name) —
-- переименовать цель. Нет цели — no-op. Занятое имя — ошибка UNIQUE (propagates).
CREATE OR REPLACE FUNCTION tracking_targets_update_name(p_tracking_target_id INTEGER, p_tracking_target_name TEXT)
RETURNS VOID
LANGUAGE sql
AS $$
    UPDATE tracking_targets
    SET tracking_target_name = p_tracking_target_name
    WHERE tracking_target_id = p_tracking_target_id;
$$;

-- tracking_targets_delete(p_tracking_target_id) — удалить цель. Нет цели — no-op.
-- Цели с активными подписками удалить нельзя: notify_subscriptions.tracking_target_id
-- FK RESTRICT (ошибка propagates).
CREATE OR REPLACE FUNCTION tracking_targets_delete(p_tracking_target_id INTEGER)
RETURNS VOID
LANGUAGE sql
AS $$
    DELETE FROM tracking_targets
    WHERE tracking_target_id = p_tracking_target_id;
$$;

-- ============================================================================
-- users
-- ============================================================================

-- users_register(p_service_id, p_external_user_id, p_username, p_language_id,
--                p_truth_language) — добавить пользователя.
-- Дубликат (service_id, external_user_id) — no-op. p_language_id NULL подставляется
-- как 1 (значение DEFAULT колонки users.language_id — английский).
CREATE OR REPLACE FUNCTION users_register(
    p_service_id       INTEGER,
    p_external_user_id BIGINT,
    p_username         TEXT,
    p_language_id      INTEGER,
    p_truth_language   TEXT
)
RETURNS VOID
LANGUAGE sql
AS $$
    -- дубликат не сжигает sequence; ON CONFLICT — страховка от гонки
    INSERT INTO users (service_id, external_user_id, username, language_id, truth_language)
    SELECT p_service_id, p_external_user_id, p_username,
           COALESCE(p_language_id, 1), -- = users.language_id DEFAULT
           p_truth_language
    WHERE NOT EXISTS (SELECT 1 FROM users
                      WHERE service_id = p_service_id
                        AND external_user_id = p_external_user_id)
    ON CONFLICT (service_id, external_user_id) DO NOTHING;
$$;

-- users_update_username(p_service_id, p_external_user_id, p_username) — обновить
-- имя пользователя; p_username может быть NULL (это нормально). Пользователь не
-- найден — no-op. Забаненному обновление РАЗРЕШЕНО (исключение из ограничения
-- на действия забаненных пользователей).
CREATE OR REPLACE FUNCTION users_update_username(
    p_service_id       INTEGER,
    p_external_user_id BIGINT,
    p_username         TEXT
)
RETURNS VOID
LANGUAGE sql
AS $$
    UPDATE users
    SET username = p_username
    WHERE service_id = p_service_id
      AND external_user_id = p_external_user_id;
$$;

-- users_update_language(p_service_id, p_external_user_id, p_language_code) —
-- обновить language_id пользователя по коду языка. Код не найден в languages —
-- ошибка. Пользователь не найден — no-op. Пользователь в blacklist — ошибка:
-- забаненному смена языка запрещена (исключение — users_update_username).
CREATE OR REPLACE FUNCTION users_update_language(
    p_service_id       INTEGER,
    p_external_user_id BIGINT,
    p_language_code    TEXT
)
RETURNS VOID
LANGUAGE plpgsql
AS $$
DECLARE
    v_language_id SMALLINT;
    v_user_id     INTEGER;
BEGIN
    SELECT user_id INTO v_user_id
    FROM users
    WHERE service_id = p_service_id
      AND external_user_id = p_external_user_id;

    -- забаненному язык не меняем (исключение — users_update_username)
    IF v_user_id IS NOT NULL
       AND EXISTS (SELECT 1 FROM blacklist WHERE user_id = v_user_id) THEN
        RAISE EXCEPTION 'users_update_language: пользователь (user_id=%) заблокирован', v_user_id;
    END IF;

    SELECT language_id INTO v_language_id
    FROM languages
    WHERE language_code = p_language_code;

    IF v_language_id IS NULL THEN
        RAISE EXCEPTION 'users_update_language: язык "%" не найден в languages', p_language_code;
    END IF;

    UPDATE users
    SET language_id = v_language_id
    WHERE service_id = p_service_id
      AND external_user_id = p_external_user_id; -- нет пользователя -> no-op
END;
$$;

-- users_update_role_id(p_user_id, p_role_id) — обновить роль пользователя.
-- Проверок нет: ручка рассчитана на доверенный внутренний контекст. Цели нет —
-- no-op; несуществующий role_id — ошибка FK.
CREATE OR REPLACE FUNCTION users_update_role_id(
    p_user_id INTEGER,
    p_role_id SMALLINT
)
RETURNS VOID
LANGUAGE sql
AS $$
    UPDATE users
    SET role_id = p_role_id
    WHERE user_id = p_user_id; -- нет пользователя -> no-op
$$;