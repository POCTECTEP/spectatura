-- Тесты SQL-функций из containers/init/postgres/03-init.sql.
-- Основной запуск: scripts/run-postgres-sql-tests.sh — поднимает одноразовый
-- postgres-контейнер, применяет init 01 -> 02 -> 03 и гоняет этот файл.
-- Ручной запуск против любого PostgreSQL с применённой схемой:
--   psql -v ON_ERROR_STOP=1 -f tests/postgres/03_functions_test.sql
\set ON_ERROR_STOP on

-- =====================================================================
-- 0. Очистка и фикстуры
-- =====================================================================
TRUNCATE blacklist, notify_subscriptions, items, users, system_data CASCADE;

-- Восстановление сидовых строк, которые тесты удаляют в ходе прогона
-- (роль 2 'Admin' — секция 7, tracking_target 3 'Purchase' — секция 11),
-- чтобы файл можно было перезапускать против одной и той же БД.
INSERT INTO roles (role_id, role_name, role_can_manage_bans)
VALUES (2, 'Admin', TRUE) ON CONFLICT DO NOTHING;
SELECT setval(pg_get_serial_sequence('roles', 'role_id'), (SELECT MAX(role_id) FROM roles));
INSERT INTO tracking_targets (tracking_target_id, tracking_target_name)
VALUES (3, 'Purchase') ON CONFLICT DO NOTHING;
SELECT setval(pg_get_serial_sequence('tracking_targets', 'tracking_target_id'), (SELECT MAX(tracking_target_id) FROM tracking_targets));

INSERT INTO items (game_id, external_item_id, item_name) VALUES (1, 999999, 'Seed Item');

-- =====================================================================
-- SECTION 1: users
-- =====================================================================
\echo '=== SECTION 1: users ==='
DO $$
DECLARE
    v_language_id SMALLINT;
    v_username    TEXT;
    v_cnt         INTEGER;
    v_role        INTEGER;
BEGIN
    -- 1.1 регистрация с language_id = NULL -> подставляется 1 (DEFAULT)
    PERFORM users_register(1, 5550001, 'alice', NULL, 'ru');
    SELECT language_id, username INTO v_language_id, v_username
    FROM users WHERE service_id = 1 AND external_user_id = 5550001;
    IF v_language_id <> 1 OR v_username <> 'alice' THEN
        RAISE EXCEPTION 'FAIL 1.1: language_id=%, username=%', v_language_id, v_username;
    END IF;
    RAISE NOTICE 'PASS 1.1: users_register с NULL language_id -> подставлен 1';

    -- 1.2 дубликат (service_id, external_user_id) -> no-op
    PERFORM users_register(1, 5550001, 'alice_dup', 1, 'ru');
    SELECT username INTO v_username FROM users WHERE service_id = 1 AND external_user_id = 5550001;
    IF v_username <> 'alice' THEN RAISE EXCEPTION 'FAIL 1.2: дубликат перезаписал username -> %', v_username; END IF;
    SELECT count(*) INTO v_cnt FROM users WHERE service_id = 1 AND external_user_id = 5550001;
    IF v_cnt <> 1 THEN RAISE EXCEPTION 'FAIL 1.2: создано % строк', v_cnt; END IF;
    RAISE NOTICE 'PASS 1.2: дубликат users_register -> no-op';

    -- 1.3 тот же external_user_id в другом сервисе -> отдельная запись
    PERFORM users_register(2, 5550001, 'carol', 1, 'tt');
    SELECT count(*) INTO v_cnt FROM users WHERE external_user_id = 5550001;
    IF v_cnt <> 2 THEN RAISE EXCEPTION 'FAIL 1.3: ожидалось 2 записи, %', v_cnt; END IF;
    RAISE NOTICE 'PASS 1.3: один external_user_id в двух сервисах -> две записи';

    -- 1.4 обновление username на NULL
    PERFORM users_update_username(1, 5550001, NULL);
    SELECT username INTO v_username FROM users WHERE service_id = 1 AND external_user_id = 5550001;
    IF v_username IS NOT NULL THEN RAISE EXCEPTION 'FAIL 1.4: username должен быть NULL, получил %', v_username; END IF;
    RAISE NOTICE 'PASS 1.4: users_update_username(NULL)';

    -- 1.5 обновление username на значение
    PERFORM users_update_username(1, 5550001, 'alice_renamed');
    SELECT username INTO v_username FROM users WHERE service_id = 1 AND external_user_id = 5550001;
    IF v_username <> 'alice_renamed' THEN RAISE EXCEPTION 'FAIL 1.5: %', v_username; END IF;
    RAISE NOTICE 'PASS 1.5: users_update_username';

    -- 1.6 обновление несуществующего пользователя -> no-op без ошибки
    PERFORM users_update_username(1, 99999999, 'ghost');
    RAISE NOTICE 'PASS 1.6: users_update_username для несуществующего -> no-op';

    -- 1.7 регистрация с несуществующим language_id -> ошибка FK
    BEGIN
        PERFORM users_register(1, 5550004, 'dave', 9999, 'ru');
        RAISE EXCEPTION 'FAIL 1.7: ожидалась ошибка FK';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 1.7: users_register с несуществующим language_id -> ошибка FK (%)', SQLERRM;
    END;

    -- 1.8 users_update_role_id: смена роли
    PERFORM users_update_role_id(
        (SELECT user_id FROM users WHERE service_id = 1 AND external_user_id = 5550001), 2);
    SELECT role_id INTO v_role FROM users WHERE service_id = 1 AND external_user_id = 5550001;
    IF v_role <> 2 THEN RAISE EXCEPTION 'FAIL 1.8: role_id=%', v_role; END IF;
    PERFORM users_update_role_id(99999999, 2); -- цель не найдена -> no-op
    RAISE NOTICE 'PASS 1.8: users_update_role_id (смена роли + no-op)';

    -- 1.9 users_update_role_id с несуществующей ролью -> ошибка FK
    BEGIN
        PERFORM users_update_role_id(
            (SELECT user_id FROM users WHERE service_id = 1 AND external_user_id = 5550001), 999999);
        RAISE EXCEPTION 'FAIL 1.9: ожидалась ошибка FK';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%foreign key%' THEN
            RAISE EXCEPTION 'FAIL 1.9: не та ошибка: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 1.9: users_update_role_id с несуществующей ролью -> ошибка FK (%)', SQLERRM;
    END;

    -- фикстурный пользователь для следующих секций
    PERFORM users_register(1, 5550002, 'bob', 1, 'en');
END $$;

-- =====================================================================
-- SECTION 2: languages
-- =====================================================================
\echo '=== SECTION 2: languages ==='
DO $$
DECLARE
    v_ru_id   SMALLINT;
    v_kk_id   SMALLINT;
    v_tr      JSONB;
    v_lang_id SMALLINT;
    v_avail    TEXT[];
    v_expected TEXT[];
BEGIN
    -- 2.1 регистрация языка с переводом
    PERFORM languages_register('ru', '{"switch": "Язык переключён на русский"}'::jsonb);
    SELECT language_id, language_translation INTO v_ru_id, v_tr
    FROM languages WHERE language_code = 'ru';
    IF v_ru_id IS NULL OR v_tr->>'switch' <> 'Язык переключён на русский' THEN
        RAISE EXCEPTION 'FAIL 2.1: ru_id=%, tr=%', v_ru_id, v_tr;
    END IF;
    RAISE NOTICE 'PASS 2.1: languages_register с переводом';

    -- 2.2 дубликат кода -> no-op (перевод не перезаписан)
    PERFORM languages_register('ru', '{"switch": "ДРУГОЙ"}'::jsonb);
    SELECT language_translation INTO v_tr FROM languages WHERE language_code = 'ru';
    IF v_tr->>'switch' <> 'Язык переключён на русский' THEN
        RAISE EXCEPTION 'FAIL 2.2: перевод перезаписан -> %', v_tr;
    END IF;
    RAISE NOTICE 'PASS 2.2: дубликат languages_register -> no-op';

    -- 2.3 язык без перевода
    PERFORM languages_simple_register('kk');
    SELECT language_id, language_translation INTO v_kk_id, v_tr FROM languages WHERE language_code = 'kk';
    IF v_kk_id IS NULL OR v_tr IS NOT NULL THEN
        RAISE EXCEPTION 'FAIL 2.3: kk_id=%, translation=%', v_kk_id, v_tr;
    END IF;
    RAISE NOTICE 'PASS 2.3: languages_simple_register -> translation NULL';

    -- 2.4 обновление перевода
    PERFORM languages_update_translation(v_kk_id, '{"switch": "Қазақша"}'::jsonb);
    SELECT language_translation INTO v_tr FROM languages WHERE language_id = v_kk_id;
    IF v_tr->>'switch' <> 'Қазақша' THEN RAISE EXCEPTION 'FAIL 2.4: %', v_tr; END IF;
    RAISE NOTICE 'PASS 2.4: languages_update_translation';

    -- 2.5 обновление перевода несуществующего языка -> no-op
    PERFORM languages_update_translation(9999, '{}'::jsonb);
    RAISE NOTICE 'PASS 2.5: languages_update_translation для несуществующего -> no-op';

    -- 2.6 удаление языка
    PERFORM languages_delete(v_kk_id);
    IF EXISTS (SELECT 1 FROM languages WHERE language_id = v_kk_id) THEN
        RAISE EXCEPTION 'FAIL 2.6: язык не удалён';
    END IF;
    PERFORM languages_delete(9999); -- no-op
    RAISE NOTICE 'PASS 2.6: languages_delete + повторное удаление -> no-op';

    -- 2.7 удаление языка по умолчанию (id=1), на который ссылаются users -> ошибка FK
    BEGIN
        PERFORM languages_delete(1);
        RAISE EXCEPTION 'FAIL 2.7: ожидалась ошибка FK';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 2.7: languages_delete(1) при ссылках users -> ошибка FK (%)', SQLERRM;
    END;

    -- 2.8 users_update_language по коду
    PERFORM users_update_language(1, 5550001, 'ru');
    SELECT language_id INTO v_lang_id FROM users WHERE service_id = 1 AND external_user_id = 5550001;
    IF v_lang_id <> v_ru_id THEN
        RAISE EXCEPTION 'FAIL 2.8: language_id=%, ожидался %', v_lang_id, v_ru_id;
    END IF;
    RAISE NOTICE 'PASS 2.8: users_update_language по коду';

    -- 2.9 users_update_language с несуществующим кодом -> ошибка
    BEGIN
        PERFORM users_update_language(1, 5550001, 'xx');
        RAISE EXCEPTION 'FAIL 2.9: ожидалась ошибка';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 2.9: users_update_language с несуществующим кодом -> ошибка (%)', SQLERRM;
    END;

    -- 2.10 users_update_language для несуществующего пользователя -> no-op
    PERFORM users_update_language(1, 99999999, 'ru');
    RAISE NOTICE 'PASS 2.10: users_update_language для несуществующего пользователя -> no-op';

    -- 2.11 languages_get_available: массив кодов языков с переводом
    -- (фикстуры удаляются до и после, чтобы тест был устойчив к перезапуску)
    DELETE FROM languages WHERE language_code IN ('tst_yes', 'tst_no');
    PERFORM languages_simple_register('tst_no');                            -- без перевода
    PERFORM languages_register('tst_yes', '{"switch": "тест"}'::jsonb);     -- с переводом
    SELECT languages_get_available() INTO v_avail;
    SELECT COALESCE(array_agg(language_code ORDER BY language_code), ARRAY[]::TEXT[])
      INTO v_expected
    FROM languages WHERE language_translation IS NOT NULL;
    IF v_avail IS DISTINCT FROM v_expected THEN
        RAISE EXCEPTION 'FAIL 2.11: результат % не совпал с эталоном %', v_avail, v_expected;
    END IF;
    IF NOT ('tst_yes' = ANY (v_avail)) THEN
        RAISE EXCEPTION 'FAIL 2.11: язык с переводом не попал в массив %', v_avail;
    END IF;
    IF 'tst_no' = ANY (v_avail) THEN
        RAISE EXCEPTION 'FAIL 2.11: язык без перевода попал в массив %', v_avail;
    END IF;
    DELETE FROM languages WHERE language_code IN ('tst_yes', 'tst_no');
    RAISE NOTICE 'PASS 2.11: languages_get_available (состав и порядок как у эталона, языки без перевода исключены)';
END $$;

-- =====================================================================
-- SECTION 3: games
-- =====================================================================
\echo '=== SECTION 3: games ==='
DO $$
DECLARE
    v_id  SMALLINT;
    v_cnt INTEGER;
BEGIN
    -- 3.1 регистрация + дубликат
    PERFORM games_register('Dota 2');
    SELECT game_id INTO v_id FROM games WHERE game_name = 'Dota 2';
    IF v_id IS NULL THEN RAISE EXCEPTION 'FAIL 3.1: игра не создана'; END IF;
    PERFORM games_register('Dota 2');
    SELECT count(*) INTO v_cnt FROM games WHERE game_name = 'Dota 2';
    IF v_cnt <> 1 THEN RAISE EXCEPTION 'FAIL 3.1: % строк', v_cnt; END IF;
    RAISE NOTICE 'PASS 3.1: games_register + дубликат -> no-op';

    -- 3.2 переименование
    PERFORM games_update_name(v_id, 'Counter-Strike 2');
    IF NOT EXISTS (SELECT 1 FROM games WHERE game_id = v_id AND game_name = 'Counter-Strike 2') THEN
        RAISE EXCEPTION 'FAIL 3.2: имя не обновлено';
    END IF;
    RAISE NOTICE 'PASS 3.2: games_update_name';

    -- 3.3 переименование несуществующей -> no-op
    PERFORM games_update_name(9999, 'ghost');
    RAISE NOTICE 'PASS 3.3: games_update_name для несуществующей -> no-op';

    -- 3.4 удаление
    PERFORM games_delete(v_id);
    IF EXISTS (SELECT 1 FROM games WHERE game_id = v_id) THEN
        RAISE EXCEPTION 'FAIL 3.4: игра не удалена';
    END IF;
    PERFORM games_delete(9999); -- no-op
    RAISE NOTICE 'PASS 3.4: games_delete + повторное удаление -> no-op';

    -- 3.5 удаление игры с предметами -> ошибка FK RESTRICT
    BEGIN
        PERFORM games_delete(1);
        RAISE EXCEPTION 'FAIL 3.5: ожидалась ошибка FK';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 3.5: games_delete(1) при наличии items -> ошибка FK RESTRICT (%)', SQLERRM;
    END;
END $$;

-- =====================================================================
-- SECTION 4: items
-- =====================================================================
\echo '=== SECTION 4: items ==='
DO $$
DECLARE
    v_i1 INTEGER; v_i2 INTEGER; v_i10 INTEGER; v_i11 INTEGER;
    v_pp NUMERIC; v_sp NUMERIC; v_pp_prev NUMERIC; v_sp_prev NUMERIC;
    v_hmin NUMERIC; v_hmax NUMERIC; v_ts TIMESTAMPTZ;
    v_arr INTEGER[];
    v_name TEXT;
    v_user INTEGER;
    v_cnt INTEGER;
    v_json JSONB;
    v_i51 INTEGER;
BEGIN
    -- 4.1 регистрация с именами (один с NULL именем)
    PERFORM items_register('[[1, 900001, "AK-47 | Redline"], [1, 900002, null]]'::jsonb);
    SELECT item_id, item_name INTO v_i1, v_name FROM items WHERE game_id = 1 AND external_item_id = 900001;
    IF v_i1 IS NULL OR v_name <> 'AK-47 | Redline' THEN RAISE EXCEPTION 'FAIL 4.1a'; END IF;
    SELECT item_name INTO v_name FROM items WHERE game_id = 1 AND external_item_id = 900002;
    IF v_name IS NOT NULL THEN RAISE EXCEPTION 'FAIL 4.1b: имя должно быть NULL'; END IF;
    RAISE NOTICE 'PASS 4.1: items_register (включая NULL item_name)';

    -- 4.2 дубликат пары -> no-op (имя не перезаписано)
    PERFORM items_register('[[1, 900001, "ДРУГОЕ ИМЯ"]]'::jsonb);
    SELECT item_name INTO v_name FROM items WHERE item_id = v_i1;
    IF v_name <> 'AK-47 | Redline' THEN RAISE EXCEPTION 'FAIL 4.2: %', v_name; END IF;
    RAISE NOTICE 'PASS 4.2: дубликат items_register -> no-op';

    -- 4.3 неверная длина элемента -> ошибка
    BEGIN
        PERFORM items_register('[[1, 900003]]'::jsonb);
        RAISE EXCEPTION 'FAIL 4.3';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 4.3: items_register с неверной длиной элемента -> ошибка (%)', SQLERRM;
    END;

    -- 4.4 не массив -> ошибка
    BEGIN
        PERFORM items_register('"oops"'::jsonb);
        RAISE EXCEPTION 'FAIL 4.4';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 4.4: items_register с не-массивом -> ошибка (%)', SQLERRM;
    END;

    -- 4.5 элемент не массив (проверяем номер в ошибке)
    BEGIN
        PERFORM items_register('[[1, 900004, "ok"], 42]'::jsonb);
        RAISE EXCEPTION 'FAIL 4.5';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%#2%' THEN RAISE EXCEPTION 'FAIL 4.5: в ошибке нет номера элемента: %', SQLERRM; END IF;
        RAISE NOTICE 'PASS 4.5: элементы-не-массивы -> ошибка с номером (%)', SQLERRM;
    END;

    -- 4.6 некорректное значение (cast error)
    BEGIN
        PERFORM items_register('[[1, "abc", "x"]]'::jsonb);
        RAISE EXCEPTION 'FAIL 4.6';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 4.6: items_register с некорректным значением -> ошибка (%)', SQLERRM;
    END;

    -- 4.7 простая регистрация без имён
    PERFORM items_simple_register('[[1, 900010], [1, 900011]]'::jsonb);
    SELECT item_id INTO v_i10 FROM items WHERE game_id = 1 AND external_item_id = 900010;
    SELECT item_id INTO v_i11 FROM items WHERE game_id = 1 AND external_item_id = 900011;
    IF v_i10 IS NULL OR v_i11 IS NULL THEN RAISE EXCEPTION 'FAIL 4.7'; END IF;
    RAISE NOTICE 'PASS 4.7: items_simple_register (имена NULL)';

    -- 4.8 неверная длина для simple_register -> ошибка
    BEGIN
        PERFORM items_simple_register('[[1, 900012, "x"]]'::jsonb);
        RAISE EXCEPTION 'FAIL 4.8';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 4.8: items_simple_register с неверной длиной -> ошибка (%)', SQLERRM;
    END;

    -- 4.9 identify_external: порядок сохраняется, ненайденный -> NULL
    SELECT items_identify_external('[[1, 900001], [1, 900010], [1, 888888]]'::jsonb) INTO v_arr;
    IF v_arr IS DISTINCT FROM ARRAY[v_i1, v_i10, NULL]::INTEGER[] THEN
        RAISE EXCEPTION 'FAIL 4.9: %', v_arr;
    END IF;
    RAISE NOTICE 'PASS 4.9: items_identify_external сохраняет порядок, ненайденный -> NULL';

    -- 4.10 identify_external: пустой массив -> пустой результат
    SELECT items_identify_external('[]'::jsonb) INTO v_arr;
    IF v_arr IS NULL OR cardinality(v_arr) <> 0 THEN
        RAISE EXCEPTION 'FAIL 4.10: %', v_arr;
    END IF;
    RAISE NOTICE 'PASS 4.10: items_identify_external для пустого входа -> пустой массив';

    -- 4.11 update_stats: сдвиг цен (previous = старые current)
    UPDATE items SET purchase_price = 10.00, sale_price = 20.00 WHERE item_id = v_i1;
    PERFORM items_update_stats('[[1, 900001, 15.50, 25.75]]'::jsonb);
    SELECT purchase_price, sale_price, previous_purchase_price, previous_sale_price
    INTO v_pp, v_sp, v_pp_prev, v_sp_prev FROM items WHERE item_id = v_i1;
    IF v_pp <> 15.50 OR v_sp <> 25.75 OR v_pp_prev <> 10.00 OR v_sp_prev <> 20.00 THEN
        RAISE EXCEPTION 'FAIL 4.11: pp=%, sp=%, prev_pp=%, prev_sp=%', v_pp, v_sp, v_pp_prev, v_sp_prev;
    END IF;
    RAISE NOTICE 'PASS 4.11: items_update_stats сдвигает цены в previous_*';

    -- 4.12 повторный сдвиг
    PERFORM items_update_stats('[[1, 900001, 30.00, 40.00]]'::jsonb);
    SELECT purchase_price, previous_purchase_price INTO v_pp, v_pp_prev FROM items WHERE item_id = v_i1;
    IF v_pp <> 30.00 OR v_pp_prev <> 15.50 THEN
        RAISE EXCEPTION 'FAIL 4.12: pp=%, prev=%', v_pp, v_pp_prev;
    END IF;
    RAISE NOTICE 'PASS 4.12: повторный items_update_stats сдвигает снова';

    -- 4.13 update_stats для несуществующего предмета -> no-op
    PERFORM items_update_stats('[[1, 999998, 1.00, 2.00]]'::jsonb);
    RAISE NOTICE 'PASS 4.13: items_update_stats для несуществующего -> no-op';

    -- 4.14 отрицательная цена -> ошибка CHECK
    BEGIN
        PERFORM items_update_stats('[[1, 900002, -5.00, 2.00]]'::jsonb);
        RAISE EXCEPTION 'FAIL 4.14';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%chk_items__prices_non_negative%' THEN
            RAISE EXCEPTION 'FAIL 4.14: не та ошибка: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 4.14: отрицательная цена -> ошибка CHECK (%)', SQLERRM;
    END;

    -- 4.15 NULL-цены допустимы
    UPDATE items SET purchase_price = 5.00, sale_price = 7.00 WHERE game_id = 1 AND external_item_id = 900002;
    PERFORM items_update_stats('[[1, 900002, null, null]]'::jsonb);
    SELECT purchase_price, previous_purchase_price INTO v_pp, v_pp_prev
    FROM items WHERE game_id = 1 AND external_item_id = 900002;
    IF v_pp IS NOT NULL OR v_pp_prev <> 5.00 THEN
        RAISE EXCEPTION 'FAIL 4.15: pp=%, prev=%', v_pp, v_pp_prev;
    END IF;
    RAISE NOTICE 'PASS 4.15: items_update_stats с NULL-ценами допустим';

    -- 4.16 hist_min
    PERFORM items_update_hist_min('[[1, 900001, 5.00, "2026-12-27T10:00:00Z"]]'::jsonb);
    SELECT hist_min, hist_min_updated INTO v_hmin, v_ts FROM items WHERE item_id = v_i1;
    IF v_hmin <> 5.00 OR v_ts <> '2026-12-27T10:00:00Z'::timestamptz THEN
        RAISE EXCEPTION 'FAIL 4.16: hmin=%, ts=%', v_hmin, v_ts;
    END IF;
    RAISE NOTICE 'PASS 4.16: items_update_hist_min';

    -- 4.17 hist_max
    PERFORM items_update_hist_max('[[1, 900001, 50.00, "2026-12-27T11:00:00Z"]]'::jsonb);
    SELECT hist_max, hist_max_updated INTO v_hmax, v_ts FROM items WHERE item_id = v_i1;
    IF v_hmax <> 50.00 OR v_ts <> '2026-12-27T11:00:00Z'::timestamptz THEN
        RAISE EXCEPTION 'FAIL 4.17: hmax=%, ts=%', v_hmax, v_ts;
    END IF;
    RAISE NOTICE 'PASS 4.17: items_update_hist_max';

    -- 4.18 hist_min > hist_max -> ошибка CHECK
    BEGIN
        PERFORM items_update_hist_min('[[1, 900001, 60.00, "2026-12-27T12:00:00Z"]]'::jsonb);
        RAISE EXCEPTION 'FAIL 4.18';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%chk_items__hist_range%' THEN
            RAISE EXCEPTION 'FAIL 4.18: не та ошибка: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 4.18: hist_min > hist_max -> ошибка CHECK (%)', SQLERRM;
    END;

    -- 4.19 hist_max < hist_min -> ошибка CHECK
    BEGIN
        PERFORM items_update_hist_max('[[1, 900001, 3.00, "2026-12-27T12:00:00Z"]]'::jsonb);
        RAISE EXCEPTION 'FAIL 4.19';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%chk_items__hist_range%' THEN
            RAISE EXCEPTION 'FAIL 4.19: не та ошибка: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 4.19: hist_max < hist_min -> ошибка CHECK (%)', SQLERRM;
    END;

    -- 4.20 update_stats с некорректным значением -> ошибка cast
    BEGIN
        PERFORM items_update_stats('[[1, 900001, "x", 2]]'::jsonb);
        RAISE EXCEPTION 'FAIL 4.20';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 4.20: items_update_stats с некорректным значением -> ошибка (%)', SQLERRM;
    END;

    -- 4.21 items_delete предмета с активной подпиской -> ошибка FK RESTRICT
    SELECT user_id INTO v_user FROM users WHERE service_id = 1 AND external_user_id = 5550001;
    INSERT INTO notify_subscriptions (user_id, item_id, tracking_target_id, preferred_price)
    VALUES (v_user, v_i10, 2, 100.00);
    BEGIN
        PERFORM items_delete(jsonb_build_array(v_i10));
        RAISE EXCEPTION 'FAIL 4.21';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%notify_subscriptions_item_id_fkey%' THEN
            RAISE EXCEPTION 'FAIL 4.21: не та ошибка: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 4.21: items_delete предмета с подпиской -> ошибка FK RESTRICT (%)', SQLERRM;
    END;
    DELETE FROM notify_subscriptions WHERE user_id = v_user AND item_id = v_i10;

    -- 4.22 items_delete: успешное удаление, no-op, неверный элемент
    PERFORM items_delete(jsonb_build_array(v_i11));
    IF EXISTS (SELECT 1 FROM items WHERE item_id = v_i11) THEN
        RAISE EXCEPTION 'FAIL 4.22a: предмет не удалён';
    END IF;
    PERFORM items_delete('[999999]'::jsonb); -- no-op
    BEGIN
        PERFORM items_delete('["abc"]'::jsonb);
        RAISE EXCEPTION 'FAIL 4.22b';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 4.22b: items_delete с некорректным элементом -> ошибка (%)', SQLERRM;
    END;
    RAISE NOTICE 'PASS 4.22: items_delete (успех + no-op + ошибка)';

    -- 4.23 items_get_by_name: мягкий поиск (регистр и кавычки не важны),
    -- дубликаты имени — все совпадения, сортировка по item_id
    PERFORM items_register('[[1, 900050, "\"Origin\" Case"], [1, 900051, "origin case"], [1, 900052, "«Origin» Case"]]'::jsonb);
    SELECT items_get_by_name('ORIGIN CASE') INTO v_json;
    IF jsonb_array_length(v_json) <> 3 THEN
        RAISE EXCEPTION 'FAIL 4.23: ожидалось 3 совпадения: %', v_json;
    END IF;
    IF (v_json->0->>0)::INTEGER <> (SELECT item_id FROM items WHERE game_id = 1 AND external_item_id = 900050)
       OR (v_json->2->>0)::INTEGER <> (SELECT item_id FROM items WHERE game_id = 1 AND external_item_id = 900052) THEN
        RAISE EXCEPTION 'FAIL 4.23: состав/порядок не те: %', v_json;
    END IF;
    RAISE NOTICE 'PASS 4.23: items_get_by_name мягкий поиск (регистр + кавычки), дубликаты имени';

    -- 4.24 items_get_by_name: purchases_count/sales_count — подписки на предмет
    PERFORM users_register(1, 5550005, 'sub-count', 1, 'ru');
    SELECT item_id INTO v_i51 FROM items WHERE game_id = 1 AND external_item_id = 900051;
    INSERT INTO notify_subscriptions (user_id, item_id, tracking_target_id, preferred_price)
    SELECT user_id, v_i51, 2, 10.00 FROM users WHERE service_id = 1 AND external_user_id = 5550001;
    INSERT INTO notify_subscriptions (user_id, item_id, tracking_target_id, preferred_price)
    SELECT user_id, v_i51, 3, 20.00 FROM users WHERE service_id = 1 AND external_user_id = 5550005;
    SELECT items_get_by_name('"origin" case') INTO v_json;
    IF (v_json->1->>0)::INTEGER <> v_i51 THEN
        RAISE EXCEPTION 'FAIL 4.24: вторая строка — не 900051: %', v_json;
    END IF;
    IF (v_json->0->>3)::INTEGER <> 0 OR (v_json->0->>4)::INTEGER <> 0 THEN
        RAISE EXCEPTION 'FAIL 4.24: у 900050 должны быть нулевые counts: %', v_json;
    END IF;
    IF (v_json->1->>3)::INTEGER <> 1 OR (v_json->1->>4)::INTEGER <> 1 THEN
        RAISE EXCEPTION 'FAIL 4.24: у 900051 должны быть counts 1/1: %', v_json;
    END IF;
    IF v_json->1->>1 IS NOT NULL OR v_json->1->>2 IS NOT NULL THEN
        RAISE EXCEPTION 'FAIL 4.24: цены 900051 должны быть null: %', v_json;
    END IF;
    DELETE FROM notify_subscriptions WHERE item_id = v_i51;
    RAISE NOTICE 'PASS 4.24: items_get_by_name считает подписки (purchases_count/sales_count)';

    -- 4.25 items_get_by_name: нет совпадений -> пустой массив
    SELECT items_get_by_name('no such item') INTO v_json;
    IF v_json <> '[]'::jsonb THEN
        RAISE EXCEPTION 'FAIL 4.25: %', v_json;
    END IF;
    RAISE NOTICE 'PASS 4.25: items_get_by_name без совпадений -> пустой массив';
END $$;

-- =====================================================================
-- SECTION 5: blacklist
-- =====================================================================
\echo '=== SECTION 5: blacklist ==='
DO $$
DECLARE
    v_admin1 INTEGER; v_admin2 INTEGER; v_userA INTEGER; v_userB INTEGER;
    v_cnt INTEGER; v_reason TEXT; v_banned_by INTEGER;
BEGIN
    -- фикстуры: два админа (role 2), два обычных пользователя (role 1)
    PERFORM users_register(1, 7000001, 'admin1', 1, 'ru');
    PERFORM users_register(1, 7000002, 'admin2', 1, 'ru');
    PERFORM users_register(1, 7000003, 'userA', 1, 'ru');
    PERFORM users_register(1, 7000004, 'userB', 1, 'ru');
    UPDATE users SET role_id = 2 WHERE service_id = 1 AND external_user_id IN (7000001, 7000002);
    SELECT user_id INTO v_admin1 FROM users WHERE service_id=1 AND external_user_id=7000001;
    SELECT user_id INTO v_admin2 FROM users WHERE service_id=1 AND external_user_id=7000002;
    SELECT user_id INTO v_userA  FROM users WHERE service_id=1 AND external_user_id=7000003;
    SELECT user_id INTO v_userB  FROM users WHERE service_id=1 AND external_user_id=7000004;

    -- 5.1 бан админом
    PERFORM blacklist_register(v_userA, v_admin1, 'spam');
    SELECT banned_by, ban_reason INTO v_banned_by, v_reason FROM blacklist WHERE user_id = v_userA;
    IF v_banned_by <> v_admin1 OR v_reason <> 'spam' THEN
        RAISE EXCEPTION 'FAIL 5.1: banned_by=%, reason=%', v_banned_by, v_reason;
    END IF;
    RAISE NOTICE 'PASS 5.1: blacklist_register админом создаёт запись';

    -- 5.2 повторный бан -> no-op (причина не изменилась)
    PERFORM blacklist_register(v_userA, v_admin1, 'spam2');
    SELECT ban_reason INTO v_reason FROM blacklist WHERE user_id = v_userA;
    IF v_reason <> 'spam' THEN RAISE EXCEPTION 'FAIL 5.2: причина изменилась -> %', v_reason; END IF;
    RAISE NOTICE 'PASS 5.2: повторный blacklist_register -> no-op (причина не тронута)';

    -- 5.3 пользователь пытается забанить другого пользователя (равные роли)
    -- -> ошибка «роль не выше» (оператор не забанен — иначе сработал бы бан-чек)
    BEGIN
        PERFORM blacklist_register(v_userA, v_userB, 'x');
        RAISE EXCEPTION 'FAIL 5.3';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%не выше роли%' THEN RAISE EXCEPTION 'FAIL 5.3: %', SQLERRM; END IF;
        RAISE NOTICE 'PASS 5.3: blacklist_register при равных ролях -> ошибка (%)', SQLERRM;
    END;

    -- 5.4 пользователь пытается забанить админа -> ошибка
    BEGIN
        PERFORM blacklist_register(v_admin1, v_userA, 'x');
        RAISE EXCEPTION 'FAIL 5.4';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 5.4: blacklist_register админа обычным пользователем -> ошибка (%)', SQLERRM;
    END;

    -- 5.5 админ пытается забанить себя -> ошибка
    BEGIN
        PERFORM blacklist_register(v_admin1, v_admin1, 'x');
        RAISE EXCEPTION 'FAIL 5.5';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 5.5: blacklist_register самого себя -> ошибка (%)', SQLERRM;
    END;

    -- 5.6 несуществующий оператор / цель -> ошибка
    BEGIN
        PERFORM blacklist_register(v_userA, 99999999, 'x');
        RAISE EXCEPTION 'FAIL 5.6a';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 5.6a: blacklist_register с несуществующим оператором -> ошибка (%)', SQLERRM;
    END;
    BEGIN
        PERFORM blacklist_register(99999999, v_admin1, 'x');
        RAISE EXCEPTION 'FAIL 5.6b';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 5.6b: blacklist_register несуществующей цели -> ошибка (%)', SQLERRM;
    END;

    -- 5.7 смена причины админом
    PERFORM blacklist_update_reason(v_userA, v_admin1, 'cheats');
    SELECT ban_reason INTO v_reason FROM blacklist WHERE user_id = v_userA;
    IF v_reason <> 'cheats' THEN RAISE EXCEPTION 'FAIL 5.7: %', v_reason; END IF;
    RAISE NOTICE 'PASS 5.7: blacklist_update_reason';

    -- 5.8 смена причины пользователем (равные роли) -> ошибка
    BEGIN
        PERFORM blacklist_update_reason(v_userA, v_userB, 'x');
        RAISE EXCEPTION 'FAIL 5.8';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 5.8: blacklist_update_reason при равных ролях -> ошибка (%)', SQLERRM;
    END;

    -- 5.9 смена причины для незабаненного -> no-op (запись не создаётся)
    PERFORM blacklist_update_reason(v_userB, v_admin1, 'x');
    SELECT count(*) INTO v_cnt FROM blacklist WHERE user_id = v_userB;
    IF v_cnt <> 0 THEN RAISE EXCEPTION 'FAIL 5.9: создана запись для незабаненного'; END IF;
    RAISE NOTICE 'PASS 5.9: blacklist_update_reason для незабаненного -> no-op';

    -- 5.10 разбан ДРУГИМ админом (не автором блокировки)
    PERFORM blacklist_delete(v_userA, v_admin2);
    IF EXISTS (SELECT 1 FROM blacklist WHERE user_id = v_userA) THEN
        RAISE EXCEPTION 'FAIL 5.10: запись не удалена';
    END IF;
    RAISE NOTICE 'PASS 5.10: blacklist_delete другим админом (не автором блокировки)';

    -- 5.11 разбан незабаненного -> no-op
    PERFORM blacklist_delete(v_userA, v_admin1);
    RAISE NOTICE 'PASS 5.11: blacklist_delete незабаненного -> no-op';

    -- 5.12 пользователь пытается разбанить -> ошибка
    BEGIN
        PERFORM blacklist_delete(v_userA, v_userA);
        RAISE EXCEPTION 'FAIL 5.12';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 5.12: blacklist_delete самим собой -> ошибка (%)', SQLERRM;
    END;

    -- 5.13 повторный blacklist_register после blacklist_delete работает
    PERFORM blacklist_register(v_userA, v_admin1, 'reban');
    IF NOT EXISTS (SELECT 1 FROM blacklist WHERE user_id = v_userA AND ban_reason = 'reban') THEN
        RAISE EXCEPTION 'FAIL 5.13';
    END IF;
    RAISE NOTICE 'PASS 5.13: повторный blacklist_register после blacklist_delete работает';
END $$;

DO $$
DECLARE
    v_admin1 INTEGER; v_userA INTEGER; v_userB INTEGER;
    v_json JSONB; v_barr BIGINT[];
BEGIN
    -- состояние после секции 5: userA забанен (5.13), админы и userB свободны
    SELECT user_id INTO v_admin1 FROM users WHERE service_id = 1 AND external_user_id = 7000001;
    SELECT user_id INTO v_userA FROM users WHERE service_id = 1 AND external_user_id = 7000003;
    SELECT user_id INTO v_userB FROM users WHERE service_id = 1 AND external_user_id = 7000004;

    -- 5.14 blacklist_get_users: группировка по сервисам (забанен только userA)
    SELECT blacklist_get_users(v_admin1) INTO v_json;
    IF v_json <> '{"1": [7000003]}'::jsonb THEN
        RAISE EXCEPTION 'FAIL 5.14: %', v_json;
    END IF;
    RAISE NOTICE 'PASS 5.14: blacklist_get_users группирует забаненных по сервисам';

    -- 5.15 blacklist_get_users: обычный пользователь -> ошибка прав
    BEGIN
        PERFORM blacklist_get_users(v_userB);
        RAISE EXCEPTION 'FAIL 5.15';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%недостаточно прав%' THEN
            RAISE EXCEPTION 'FAIL 5.15: не та ошибка: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 5.15: blacklist_get_users обычным пользователем -> ошибка (%)', SQLERRM;
    END;

    -- 5.16 blacklist_get_users: забаненный оператор -> ошибка блокировки
    -- (проверка бана приоритетнее ролевой)
    BEGIN
        PERFORM blacklist_get_users(v_userA);
        RAISE EXCEPTION 'FAIL 5.16';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%заблокирован%' THEN
            RAISE EXCEPTION 'FAIL 5.16: не та ошибка: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 5.16: blacklist_get_users забаненным -> ошибка (%)', SQLERRM;
    END;

    -- 5.17 blacklist_get_users: несуществующий оператор -> ошибка
    BEGIN
        PERFORM blacklist_get_users(99999999);
        RAISE EXCEPTION 'FAIL 5.17';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%не найден%' THEN
            RAISE EXCEPTION 'FAIL 5.17: не та ошибка: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 5.17: blacklist_get_users с несуществующим оператором -> ошибка (%)', SQLERRM;
    END;

    -- 5.18 blacklist_get_users_by_service: список по сервису; сервис без банов -> []
    SELECT blacklist_get_users_by_service(v_admin1, 1) INTO v_barr;
    IF v_barr IS DISTINCT FROM ARRAY[7000003]::BIGINT[] THEN
        RAISE EXCEPTION 'FAIL 5.18: %', v_barr;
    END IF;
    SELECT blacklist_get_users_by_service(v_admin1, 2) INTO v_barr;
    IF v_barr IS NULL OR cardinality(v_barr) <> 0 THEN
        RAISE EXCEPTION 'FAIL 5.18b: %', v_barr;
    END IF;
    RAISE NOTICE 'PASS 5.18: blacklist_get_users_by_service (список + пустой сервис)';

    -- 5.19 blacklist_get_users_by_service: проверки оператора — как в get_users
    BEGIN
        PERFORM blacklist_get_users_by_service(v_userB, 1);
        RAISE EXCEPTION 'FAIL 5.19a';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%недостаточно прав%' THEN
            RAISE EXCEPTION 'FAIL 5.19a: не та ошибка: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 5.19a: blacklist_get_users_by_service обычным пользователем -> ошибка (%)', SQLERRM;
    END;

    BEGIN
        PERFORM blacklist_get_users_by_service(v_userA, 1);
        RAISE EXCEPTION 'FAIL 5.19b';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%заблокирован%' THEN
            RAISE EXCEPTION 'FAIL 5.19b: не та ошибка: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 5.19b: blacklist_get_users_by_service забаненным -> ошибка (%)', SQLERRM;
    END;

    BEGIN
        PERFORM blacklist_get_users_by_service(99999999, 1);
        RAISE EXCEPTION 'FAIL 5.19c';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%не найден%' THEN
            RAISE EXCEPTION 'FAIL 5.19c: не та ошибка: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 5.19c: blacklist_get_users_by_service с несуществующим оператором -> ошибка (%)', SQLERRM;
    END;
END $$;

-- =====================================================================
-- SECTION 6: notify_subscriptions
-- =====================================================================
\echo '=== SECTION 6: notify_subscriptions ==='
DO $$
DECLARE
    v_tariff SMALLINT;
    v_u1 INTEGER; v_u2 INTEGER;
    v_iA INTEGER; v_iB INTEGER; v_iC INTEGER; v_iD INTEGER; v_iSimple INTEGER;
    v_result TEXT;
    v_cnt INTEGER;
    v_target SMALLINT; v_price NUMERIC;
BEGIN
    -- фикстуры
    PERFORM tariffs_register('ZZ-Test-Limit', 2, false, false);
    SELECT tariff_id INTO v_tariff FROM tariffs WHERE tariff_name = 'ZZ-Test-Limit';

    PERFORM items_register('[[1, 900020, "Item A"], [1, 900021, "Item B"], [1, 900022, "Item C"], [1, 900023, "Item D"]]'::jsonb);
    SELECT item_id INTO v_iA FROM items WHERE game_id=1 AND external_item_id=900020;
    SELECT item_id INTO v_iB FROM items WHERE game_id=1 AND external_item_id=900021;
    SELECT item_id INTO v_iC FROM items WHERE game_id=1 AND external_item_id=900022;
    SELECT item_id INTO v_iD FROM items WHERE game_id=1 AND external_item_id=900023;
    PERFORM items_simple_register('[[1, 900030]]'::jsonb);
    SELECT item_id INTO v_iSimple FROM items WHERE game_id=1 AND external_item_id=900030;

    PERFORM users_register(1, 8000001, 'sub1', 1, 'ru');
    PERFORM users_register(1, 8000002, 'sub2', 1, 'ru');
    SELECT user_id INTO v_u1 FROM users WHERE service_id=1 AND external_user_id=8000001;
    SELECT user_id INTO v_u2 FROM users WHERE service_id=1 AND external_user_id=8000002;
    UPDATE users SET tariff_id = v_tariff WHERE user_id IN (v_u1, v_u2);

    -- 6.1 новая подписка -> возвращает NULL
    v_result := notify_subscriptions_register(1, 8000001, 1, 900020, 2, 100.00);
    IF v_result IS NOT NULL THEN RAISE EXCEPTION 'FAIL 6.1: при новой вставке возврат %', v_result; END IF;
    SELECT tracking_target_id, preferred_price INTO v_target, v_price
    FROM notify_subscriptions WHERE user_id = v_u1 AND item_id = v_iA;
    IF v_target <> 2 OR v_price <> 100.00 THEN
        RAISE EXCEPTION 'FAIL 6.1: target=%, price=%', v_target, v_price;
    END IF;
    RAISE NOTICE 'PASS 6.1: новая подписка -> возврат NULL, запись создана';

    -- 6.2 перезапись -> возвращает item_name, поля обновлены, строка одна
    v_result := notify_subscriptions_register(1, 8000001, 1, 900020, 3, 200.00);
    IF v_result <> 'Item A' THEN RAISE EXCEPTION 'FAIL 6.2: возврат %', v_result; END IF;
    SELECT tracking_target_id, preferred_price INTO v_target, v_price
    FROM notify_subscriptions WHERE user_id = v_u1 AND item_id = v_iA;
    IF v_target <> 3 OR v_price <> 200.00 THEN
        RAISE EXCEPTION 'FAIL 6.2: target=%, price=%', v_target, v_price;
    END IF;
    SELECT count(*) INTO v_cnt FROM notify_subscriptions WHERE user_id = v_u1 AND item_id = v_iA;
    IF v_cnt <> 1 THEN RAISE EXCEPTION 'FAIL 6.2: % строк', v_cnt; END IF;
    RAISE NOTICE 'PASS 6.2: перезапись подписки -> возврат item_name, UPDATE без дубликата';

    -- 6.3 Monitor (target=1): цена принудительно NULL даже если передана
    v_result := notify_subscriptions_register(1, 8000001, 1, 900021, 1, 999.99);
    IF v_result IS NOT NULL THEN RAISE EXCEPTION 'FAIL 6.3'; END IF;
    SELECT preferred_price INTO v_price FROM notify_subscriptions WHERE user_id = v_u1 AND item_id = v_iB;
    IF v_price IS NOT NULL THEN
        RAISE EXCEPTION 'FAIL 6.3: цена должна быть NULL, получена %', v_price;
    END IF;
    RAISE NOTICE 'PASS 6.3: Monitor (target=1) -> preferred_price принудительно NULL';

    -- 6.4 перезапись Monitor -> всё ещё NULL, возвращается имя
    v_result := notify_subscriptions_register(1, 8000001, 1, 900021, 1, 555.00);
    IF v_result <> 'Item B' THEN RAISE EXCEPTION 'FAIL 6.4: %', v_result; END IF;
    SELECT preferred_price INTO v_price FROM notify_subscriptions WHERE user_id = v_u1 AND item_id = v_iB;
    IF v_price IS NOT NULL THEN RAISE EXCEPTION 'FAIL 6.4: цена не NULL: %', v_price; END IF;
    RAISE NOTICE 'PASS 6.4: перезапись Monitor -> имя возвращается, цена остаётся NULL';

    -- 6.5 Sale (2) без цены -> ошибка
    BEGIN
        PERFORM notify_subscriptions_register(1, 8000001, 1, 900022, 2, NULL);
        RAISE EXCEPTION 'FAIL 6.5';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%preferred_price обязателен%' THEN
            RAISE EXCEPTION 'FAIL 6.5: не та ошибка: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 6.5: Sale (2) без цены -> ошибка (%)', SQLERRM;
    END;

    -- 6.6 Purchase (3) без цены -> ошибка
    BEGIN
        PERFORM notify_subscriptions_register(1, 8000001, 1, 900022, 3, NULL);
        RAISE EXCEPTION 'FAIL 6.6';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 6.6: Purchase (3) без цены -> ошибка (%)', SQLERRM;
    END;

    -- 6.7 несуществующий пользователь -> ошибка
    BEGIN
        PERFORM notify_subscriptions_register(1, 99999999, 1, 900020, 2, 10.00);
        RAISE EXCEPTION 'FAIL 6.7';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 6.7: подписка для несуществующего пользователя -> ошибка (%)', SQLERRM;
    END;

    -- 6.8 несуществующий предмет -> ошибка
    BEGIN
        PERFORM notify_subscriptions_register(1, 8000001, 1, 888888, 2, 10.00);
        RAISE EXCEPTION 'FAIL 6.8';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 6.8: подписка на несуществующий предмет -> ошибка (%)', SQLERRM;
    END;

    -- 6.9 лимит тарифа (2): новая подпись вытесняет самую старую
    -- сейчас у v_u1 две подписки: 900020 (старшая), 900021
    v_result := notify_subscriptions_register(1, 8000001, 1, 900022, 2, 50.00);
    IF v_result IS NOT NULL THEN RAISE EXCEPTION 'FAIL 6.9'; END IF;
    IF EXISTS (SELECT 1 FROM notify_subscriptions WHERE user_id = v_u1 AND item_id = v_iA) THEN
        RAISE EXCEPTION 'FAIL 6.9: старая подписка не удалена';
    END IF;
    SELECT count(*) INTO v_cnt FROM notify_subscriptions WHERE user_id = v_u1;
    IF v_cnt <> 2 THEN RAISE EXCEPTION 'FAIL 6.9: подписок %, ожидалось 2', v_cnt; END IF;
    IF NOT EXISTS (SELECT 1 FROM notify_subscriptions WHERE user_id = v_u1 AND item_id = v_iB) THEN
        RAISE EXCEPTION 'FAIL 6.9: средняя подписка потеряна';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM notify_subscriptions WHERE user_id = v_u1 AND item_id = v_iC) THEN
        RAISE EXCEPTION 'FAIL 6.9: новая подписка не создана';
    END IF;
    RAISE NOTICE 'PASS 6.9: лимит тарифа -> новая запись вытесняет самую старую';

    -- 6.10 перезапись на пределе лимита НЕ вытесняет
    v_result := notify_subscriptions_register(1, 8000001, 1, 900021, 3, 77.00);
    IF v_result <> 'Item B' THEN RAISE EXCEPTION 'FAIL 6.10: %', v_result; END IF;
    SELECT count(*) INTO v_cnt FROM notify_subscriptions WHERE user_id = v_u1;
    IF v_cnt <> 2 THEN RAISE EXCEPTION 'FAIL 6.10: вытеснение при перезаписи, подписок %', v_cnt; END IF;
    RAISE NOTICE 'PASS 6.10: перезапись на пределе лимита НЕ вытесняет';

    -- 6.11 перезапись предмета без имени -> возвращает NULL (имя NULL), без ошибки
    v_result := notify_subscriptions_register(1, 8000002, 1, 900030, 2, 10.00);
    IF v_result IS NOT NULL THEN RAISE EXCEPTION 'FAIL 6.11a'; END IF;
    v_result := notify_subscriptions_register(1, 8000002, 1, 900030, 3, 20.00);
    IF v_result IS NOT NULL THEN
        RAISE EXCEPTION 'FAIL 6.11b: у предмета без имени возврат должен быть NULL, получен %', v_result;
    END IF;
    RAISE NOTICE 'PASS 6.11: перезапись предмета без имени -> возврат NULL, без ошибки';

    -- 6.12 удаление подписки
    PERFORM notify_subscriptions_delete(1, 8000001, 1, 900022);
    IF EXISTS (SELECT 1 FROM notify_subscriptions WHERE user_id = v_u1 AND item_id = v_iC) THEN
        RAISE EXCEPTION 'FAIL 6.12: подписка не удалена';
    END IF;
    RAISE NOTICE 'PASS 6.12: notify_subscriptions_delete удаляет подписку';

    -- 6.13 удаление при несуществующем пользователе -> no-op
    PERFORM notify_subscriptions_delete(1, 99999999, 1, 900021);
    IF NOT EXISTS (SELECT 1 FROM notify_subscriptions WHERE user_id = v_u1 AND item_id = v_iB) THEN
        RAISE EXCEPTION 'FAIL 6.13: чужая подписка удалена';
    END IF;
    RAISE NOTICE 'PASS 6.13: notify_subscriptions_delete с несуществующим пользователем -> no-op';

    -- 6.14 удаление при несуществующем предмете -> no-op
    PERFORM notify_subscriptions_delete(1, 8000001, 1, 888888);
    RAISE NOTICE 'PASS 6.14: notify_subscriptions_delete с несуществующим предметом -> no-op';
END $$;

-- =====================================================================
-- SECTION 7: roles
-- =====================================================================
\echo '=== SECTION 7: roles ==='
DO $$
DECLARE
    v_id SMALLINT;
    v_cnt INTEGER;
BEGIN
    -- 7.1 регистрация + дубликат
    PERFORM roles_register('ZZ-Moderator', true);
    SELECT role_id INTO v_id FROM roles WHERE role_name = 'ZZ-Moderator';
    IF v_id IS NULL THEN RAISE EXCEPTION 'FAIL 7.1: роль не создана'; END IF;
    PERFORM roles_register('ZZ-Moderator', false);
    SELECT count(*) INTO v_cnt FROM roles WHERE role_name = 'ZZ-Moderator';
    IF v_cnt <> 1 THEN RAISE EXCEPTION 'FAIL 7.1: % строк', v_cnt; END IF;
    RAISE NOTICE 'PASS 7.1: roles_register + дубликат -> no-op';

    -- 7.2 удаление
    PERFORM roles_delete(v_id);
    IF EXISTS (SELECT 1 FROM roles WHERE role_id = v_id) THEN
        RAISE EXCEPTION 'FAIL 7.2: роль не удалена';
    END IF;
    PERFORM roles_delete(9999); -- no-op
    RAISE NOTICE 'PASS 7.2: roles_delete + повторное удаление -> no-op';

    -- 7.3 удаление роли по умолчанию (id=1), на которую ссылаются users -> ошибка FK
    BEGIN
        PERFORM roles_delete(1);
        RAISE EXCEPTION 'FAIL 7.3';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 7.3: roles_delete(1) при ссылках users -> ошибка FK (%)', SQLERRM;
    END;

    -- 7.4 удаление роли 2 (Admin): пользователи получают role_id = DEFAULT (1)
    PERFORM roles_delete(2);
    SELECT count(*) INTO v_cnt FROM users WHERE role_id = 2;
    IF v_cnt <> 0 THEN RAISE EXCEPTION 'FAIL 7.4: осталось % пользователей с ролью 2', v_cnt; END IF;
    RAISE NOTICE 'PASS 7.4: roles_delete(2) -> пользователи переведены на DEFAULT role 1';
END $$;

-- =====================================================================
-- SECTION 8: services
-- =====================================================================
\echo '=== SECTION 8: services ==='
DO $$
DECLARE
    v_id SMALLINT;
    v_cnt INTEGER;
BEGIN
    -- 8.1 регистрация + дубликат
    PERFORM services_register('ZZ-WhatsApp');
    SELECT service_id INTO v_id FROM services WHERE service_name = 'ZZ-WhatsApp';
    IF v_id IS NULL THEN RAISE EXCEPTION 'FAIL 8.1: сервис не создан'; END IF;
    PERFORM services_register('ZZ-WhatsApp');
    SELECT count(*) INTO v_cnt FROM services WHERE service_name = 'ZZ-WhatsApp';
    IF v_cnt <> 1 THEN RAISE EXCEPTION 'FAIL 8.1: %', v_cnt; END IF;
    RAISE NOTICE 'PASS 8.1: services_register + дубликат -> no-op';

    -- 8.2 удаление
    PERFORM services_delete(v_id);
    IF EXISTS (SELECT 1 FROM services WHERE service_id = v_id) THEN
        RAISE EXCEPTION 'FAIL 8.2: сервис не удалён';
    END IF;
    PERFORM services_delete(9999); -- no-op
    RAISE NOTICE 'PASS 8.2: services_delete + повторное удаление -> no-op';

    -- 8.3 удаление сервиса с пользователями -> ошибка FK RESTRICT
    BEGIN
        PERFORM services_delete(1);
        RAISE EXCEPTION 'FAIL 8.3';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 8.3: services_delete(1) при ссылках users -> ошибка FK RESTRICT (%)', SQLERRM;
    END;
END $$;

-- =====================================================================
-- SECTION 9: system_data
-- =====================================================================
\echo '=== SECTION 9: system_data ==='
DO $$
DECLARE
    v JSONB;
BEGIN
    -- 9.1 запись + чтение
    PERFORM system_data_write('ZZ-key1', '{"a": 1}'::jsonb);
    SELECT system_data_read('ZZ-key1') INTO v;
    IF v IS DISTINCT FROM '{"a": 1}'::jsonb THEN RAISE EXCEPTION 'FAIL 9.1: %', v; END IF;
    RAISE NOTICE 'PASS 9.1: system_data_write + system_data_read';

    -- 9.2 upsert
    PERFORM system_data_write('ZZ-key1', '{"a": 2}'::jsonb);
    SELECT system_data_read('ZZ-key1') INTO v;
    IF v IS DISTINCT FROM '{"a": 2}'::jsonb THEN RAISE EXCEPTION 'FAIL 9.2: %', v; END IF;
    RAISE NOTICE 'PASS 9.2: system_data_write перезаписывает (upsert)';

    -- 9.3 читаем отсутствующий ключ -> NULL
    SELECT system_data_read('ZZ-missing') INTO v;
    IF v IS NOT NULL THEN RAISE EXCEPTION 'FAIL 9.3: %', v; END IF;
    RAISE NOTICE 'PASS 9.3: system_data_read отсутствующего ключа -> NULL';

    -- 9.4 удаление
    PERFORM system_data_delete('ZZ-key1');
    SELECT system_data_read('ZZ-key1') INTO v;
    IF v IS NOT NULL THEN RAISE EXCEPTION 'FAIL 9.4: ключ не удалён'; END IF;
    PERFORM system_data_delete('ZZ-key1'); -- no-op
    RAISE NOTICE 'PASS 9.4: system_data_delete + повторное удаление -> no-op';
END $$;

-- =====================================================================
-- SECTION 10: tariffs
-- =====================================================================
\echo '=== SECTION 10: tariffs ==='
DO $$
DECLARE
    v_id SMALLINT;
    v_limit INTEGER;
    v_info JSONB;
BEGIN
    -- 10.1 регистрация
    PERFORM tariffs_register('ZZ-Tariff', 5, true, false);
    SELECT tariff_id INTO v_id FROM tariffs WHERE tariff_name = 'ZZ-Tariff';
    IF v_id IS NULL THEN RAISE EXCEPTION 'FAIL 10.1: тариф не создан'; END IF;
    RAISE NOTICE 'PASS 10.1: tariffs_register';

    -- 10.2 дубликат -> no-op
    PERFORM tariffs_register('ZZ-Tariff', 99, false, false);
    SELECT tariff_tracking_items_limit INTO v_limit FROM tariffs WHERE tariff_id = v_id;
    IF v_limit <> 5 THEN RAISE EXCEPTION 'FAIL 10.2: limit=%', v_limit; END IF;
    RAISE NOTICE 'PASS 10.2: дубликат tariffs_register -> no-op';

    -- 10.3 get_tracking_items_limit
    SELECT tariffs_get_tracking_items_limit(v_id) INTO v_limit;
    IF v_limit <> 5 THEN RAISE EXCEPTION 'FAIL 10.3: %', v_limit; END IF;
    SELECT tariffs_get_tracking_items_limit(9999) INTO v_limit;
    IF v_limit IS NOT NULL THEN RAISE EXCEPTION 'FAIL 10.3b: %', v_limit; END IF;
    RAISE NOTICE 'PASS 10.3: tariffs_get_tracking_items_limit (включая несуществующий -> NULL)';

    -- 10.4 get_whole_info
    SELECT tariffs_get_whole_info(v_id) INTO v_info;
    IF v_info IS DISTINCT FROM
       '{"tariff_tracking_items_limit": 5, "tariff_include_user_caching": true, "tariff_include_priority_notification": false}'::jsonb
    THEN
        RAISE EXCEPTION 'FAIL 10.4: %', v_info;
    END IF;
    SELECT tariffs_get_whole_info(9999) INTO v_info;
    IF v_info IS NOT NULL THEN RAISE EXCEPTION 'FAIL 10.4b: %', v_info; END IF;
    RAISE NOTICE 'PASS 10.4: tariffs_get_whole_info (формат + несуществующий -> NULL)';

    -- 10.5 limit <= 0 -> ошибка CHECK
    BEGIN
        PERFORM tariffs_register('ZZ-Bad', 0, false, false);
        RAISE EXCEPTION 'FAIL 10.5';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%chk_tariffs__tracking_limit_positive%' THEN
            RAISE EXCEPTION 'FAIL 10.5: не та ошибка: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 10.5: tariffs_register с limit=0 -> ошибка CHECK (%)', SQLERRM;
    END;

    -- 10.6 переименование
    PERFORM tariffs_update_name(v_id, 'ZZ-Tariff-Renamed');
    IF NOT EXISTS (SELECT 1 FROM tariffs WHERE tariff_id = v_id AND tariff_name = 'ZZ-Tariff-Renamed') THEN
        RAISE EXCEPTION 'FAIL 10.6: имя не обновлено';
    END IF;
    PERFORM tariffs_update_name(9999, 'ghost'); -- no-op
    RAISE NOTICE 'PASS 10.6: tariffs_update_name + несуществующий -> no-op';

    -- 10.7 переименование в занятое имя -> ошибка UNIQUE
    BEGIN
        PERFORM tariffs_update_name(v_id, 'Free');
        RAISE EXCEPTION 'FAIL 10.7';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 10.7: tariffs_update_name в занятое имя -> ошибка UNIQUE (%)', SQLERRM;
    END;

    -- 10.8 удаление
    PERFORM tariffs_delete(v_id);
    IF EXISTS (SELECT 1 FROM tariffs WHERE tariff_id = v_id) THEN
        RAISE EXCEPTION 'FAIL 10.8: тариф не удалён';
    END IF;
    PERFORM tariffs_delete(9999); -- no-op
    RAISE NOTICE 'PASS 10.8: tariffs_delete + повторное удаление -> no-op';

    -- 10.9 удаление тарифа по умолчанию (id=1), на который ссылаются users -> ошибка FK
    BEGIN
        PERFORM tariffs_delete(1);
        RAISE EXCEPTION 'FAIL 10.9';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        RAISE NOTICE 'PASS 10.9: tariffs_delete(1) при ссылках users -> ошибка FK (%)', SQLERRM;
    END;
END $$;

-- =====================================================================
-- SECTION 11: tracking_targets
-- =====================================================================
\echo '=== SECTION 11: tracking_targets ==='
DO $$
DECLARE
    v_id SMALLINT;
    v_cnt INTEGER;
BEGIN
    -- 11.1 регистрация + дубликат
    PERFORM tracking_targets_register('ZZ-Watch');
    SELECT tracking_target_id INTO v_id FROM tracking_targets WHERE tracking_target_name = 'ZZ-Watch';
    IF v_id IS NULL THEN RAISE EXCEPTION 'FAIL 11.1: цель не создана'; END IF;
    PERFORM tracking_targets_register('ZZ-Watch');
    SELECT count(*) INTO v_cnt FROM tracking_targets WHERE tracking_target_name = 'ZZ-Watch';
    IF v_cnt <> 1 THEN RAISE EXCEPTION 'FAIL 11.1: %', v_cnt; END IF;
    RAISE NOTICE 'PASS 11.1: tracking_targets_register + дубликат -> no-op';

    -- 11.2 переименование
    PERFORM tracking_targets_update_name(v_id, 'ZZ-Observe');
    IF NOT EXISTS (SELECT 1 FROM tracking_targets WHERE tracking_target_id = v_id AND tracking_target_name = 'ZZ-Observe') THEN
        RAISE EXCEPTION 'FAIL 11.2: имя не обновлено';
    END IF;
    PERFORM tracking_targets_update_name(9999, 'ghost'); -- no-op
    RAISE NOTICE 'PASS 11.2: tracking_targets_update_name + несуществующий -> no-op';

    -- 11.3 удаление цели с активной подпиской -> ошибка FK RESTRICT
    -- (у v_u1 есть подписка на 900021 с target=3, у v_u2 — на 900030 с target=3)
    BEGIN
        PERFORM tracking_targets_delete(3);
        RAISE EXCEPTION 'FAIL 11.3';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%notify_subscriptions_tracking_target_id_fkey%' THEN
            RAISE EXCEPTION 'FAIL 11.3: не та ошибка: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 11.3: tracking_targets_delete(3) при активной подписке -> ошибка FK RESTRICT (%)', SQLERRM;
    END;

    -- 11.4 чистим подписки и удаляем цель
    PERFORM notify_subscriptions_delete(1, 8000001, 1, 900021);
    PERFORM notify_subscriptions_delete(1, 8000002, 1, 900030);
    PERFORM tracking_targets_delete(3);
    IF EXISTS (SELECT 1 FROM tracking_targets WHERE tracking_target_id = 3) THEN
        RAISE EXCEPTION 'FAIL 11.4: цель не удалена';
    END IF;
    RAISE NOTICE 'PASS 11.4: tracking_targets_delete после очистки подписок -> успех';

    -- 11.5 удаление созданной цели + no-op
    PERFORM tracking_targets_delete(v_id);
    IF EXISTS (SELECT 1 FROM tracking_targets WHERE tracking_target_id = v_id) THEN
        RAISE EXCEPTION 'FAIL 11.5: цель не удалена';
    END IF;
    PERFORM tracking_targets_delete(9999); -- no-op
    RAISE NOTICE 'PASS 11.5: tracking_targets_delete + повторное удаление -> no-op';
END $$;

-- =====================================================================
-- SECTION 12: забаненный пользователь — ограничения
-- =====================================================================
\echo '=== SECTION 12: banned user restrictions ==='
DO $$
DECLARE
    v_role   SMALLINT;
    v_admin  INTEGER;
    v_banned INTEGER;
    v_clean  INTEGER;
    v_item   INTEGER;
    v_lang   SMALLINT;
    v_name   TEXT;
    v_cnt    INTEGER;
    v_res    TEXT;
BEGIN
    -- фикстуры: новая роль (роль 2 удалена в секции 7), админ, забаненный, чистый пользователь
    PERFORM roles_register('ZZ-Admin-X', true);
    SELECT role_id INTO v_role FROM roles WHERE role_name = 'ZZ-Admin-X';

    PERFORM users_register(1, 8300000, 'ban_admin', 1, 'ru');
    PERFORM users_register(1, 8300001, 'banned_user', 1, 'ru');
    PERFORM users_register(1, 8300002, 'clean_user', 1, 'ru');
    SELECT user_id INTO v_admin  FROM users WHERE service_id = 1 AND external_user_id = 8300000;
    SELECT user_id INTO v_banned FROM users WHERE service_id = 1 AND external_user_id = 8300001;
    SELECT user_id INTO v_clean  FROM users WHERE service_id = 1 AND external_user_id = 8300002;
    UPDATE users SET role_id = v_role WHERE user_id = v_admin;

    SELECT item_id INTO v_item FROM items WHERE game_id = 1 AND external_item_id = 900020;
    IF v_item IS NULL THEN RAISE EXCEPTION 'FAIL 12.0: предмет 900020 не найден'; END IF;

    PERFORM blacklist_register(v_banned, v_admin, 'test ban');

    -- 12.1 register забаненному -> ошибка, подписка НЕ создана
    BEGIN
        PERFORM notify_subscriptions_register(1, 8300001, 1, 900020, 2, 50.00);
        RAISE EXCEPTION 'FAIL 12.1: ожидалась ошибка';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%заблокирован%' THEN RAISE EXCEPTION 'FAIL 12.1: не та ошибка: %', SQLERRM; END IF;
        RAISE NOTICE 'PASS 12.1: register забаненному -> ошибка (%)', SQLERRM;
    END;
    SELECT count(*) INTO v_cnt FROM notify_subscriptions WHERE user_id = v_banned;
    IF v_cnt <> 0 THEN RAISE EXCEPTION 'FAIL 12.1b: подписка всё-таки создана'; END IF;

    -- 12.2 симуляция «был подписан до бана»: прямая вставка в обход функции
    INSERT INTO notify_subscriptions (user_id, item_id, tracking_target_id, preferred_price)
    VALUES (v_banned, v_item, 2, 50.00);

    -- 12.3 delete забаненному -> ошибка, подписка НЕ удалена
    BEGIN
        PERFORM notify_subscriptions_delete(1, 8300001, 1, 900020);
        RAISE EXCEPTION 'FAIL 12.3';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%заблокирован%' THEN RAISE EXCEPTION 'FAIL 12.3: %', SQLERRM; END IF;
        RAISE NOTICE 'PASS 12.3: delete забаненному -> ошибка (%)', SQLERRM;
    END;
    SELECT count(*) INTO v_cnt FROM notify_subscriptions WHERE user_id = v_banned AND item_id = v_item;
    IF v_cnt <> 1 THEN RAISE EXCEPTION 'FAIL 12.3b: подписка удалена, хотя должна была остаться'; END IF;

    -- 12.4 смена языка забаненному -> ошибка, language_id не изменён
    SELECT language_id INTO v_lang FROM users WHERE user_id = v_banned; -- = 1 (DEFAULT)
    BEGIN
        PERFORM users_update_language(1, 8300001, 'ru');
        RAISE EXCEPTION 'FAIL 12.4';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%заблокирован%' THEN RAISE EXCEPTION 'FAIL 12.4: %', SQLERRM; END IF;
        RAISE NOTICE 'PASS 12.4: update_language забаненному -> ошибка (%)', SQLERRM;
    END;
    SELECT language_id INTO v_lang FROM users WHERE user_id = v_banned;
    IF v_lang <> 1 THEN RAISE EXCEPTION 'FAIL 12.4b: язык всё-таки сменился на %', v_lang; END IF;

    -- 12.5 update_username забаненному -> РАЗРЕШЁН (исключение)
    PERFORM users_update_username(1, 8300001, 'banned_renamed');
    SELECT username INTO v_name FROM users WHERE user_id = v_banned;
    IF v_name <> 'banned_renamed' THEN RAISE EXCEPTION 'FAIL 12.5: %', v_name; END IF;
    RAISE NOTICE 'PASS 12.5: update_username забанному разрешён';

    -- 12.6 регрессия: небаненный пользователь оформляет подписку как обычно
    v_res := notify_subscriptions_register(1, 8300002, 1, 900020, 2, 50.00);
    IF v_res IS NOT NULL THEN RAISE EXCEPTION 'FAIL 12.6: %', v_res; END IF;
    SELECT count(*) INTO v_cnt FROM notify_subscriptions WHERE user_id = v_clean AND item_id = v_item;
    IF v_cnt <> 1 THEN RAISE EXCEPTION 'FAIL 12.6b: подписка чистого пользователя не создана'; END IF;
    RAISE NOTICE 'PASS 12.6: небаненный пользователь — подписка оформляется (регрессия)';

    -- 12.7 приоритет проверок: забаненный + несуществующий предмет -> ошибка бана
    BEGIN
        PERFORM notify_subscriptions_register(1, 8300001, 1, 888888, 2, 50.00);
        RAISE EXCEPTION 'FAIL 12.7';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%заблокирован%' THEN
            RAISE EXCEPTION 'FAIL 12.7: проверка бана должна идти раньше поиска предмета: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 12.7: ошибка бана приоритетнее поиска предмета';
    END;
END $$;

-- =====================================================================
-- SECTION 13: оператор blacklist — role_can_manage_bans и собственный бан
-- =====================================================================
\echo '=== SECTION 13: blacklist operator restrictions ==='
DO $$
DECLARE
    v_super  INTEGER;
    v_banops INTEGER;
    v_noban  INTEGER;
    v_clean  INTEGER;
    v_usera  INTEGER;
    v_id     SMALLINT;
BEGIN
    -- фикстуры: порядок регистрации важен — ZZ-SuperAdmin зарегистрирован
    -- последним, поэтому его role_id самый высокий (проверка ролей идёт первой)
    PERFORM roles_register('ZZ-BanOps', true);
    PERFORM roles_register('ZZ-NoBanOps', false);
    PERFORM roles_register('ZZ-SuperAdmin', true);

    PERFORM users_register(1, 8300010, 'super_admin2', 1, 'ru');
    PERFORM users_register(1, 8300011, 'banops_user', 1, 'ru');
    PERFORM users_register(1, 8300012, 'noban_user', 1, 'ru');
    SELECT user_id INTO v_super  FROM users WHERE service_id = 1 AND external_user_id = 8300010;
    SELECT user_id INTO v_banops FROM users WHERE service_id = 1 AND external_user_id = 8300011;
    SELECT user_id INTO v_noban  FROM users WHERE service_id = 1 AND external_user_id = 8300012;
    SELECT user_id INTO v_clean  FROM users WHERE service_id = 1 AND external_user_id = 8300002; -- секция 12
    SELECT user_id INTO v_usera  FROM users WHERE service_id = 1 AND external_user_id = 7000003; -- секция 5, забанен

    SELECT role_id INTO v_id FROM roles WHERE role_name = 'ZZ-SuperAdmin';
    UPDATE users SET role_id = v_id WHERE user_id = v_super;
    SELECT role_id INTO v_id FROM roles WHERE role_name = 'ZZ-BanOps';
    UPDATE users SET role_id = v_id WHERE user_id = v_banops;
    SELECT role_id INTO v_id FROM roles WHERE role_name = 'ZZ-NoBanOps';
    UPDATE users SET role_id = v_id WHERE user_id = v_noban;

    -- 13.1 позитивная регрессия: супер-админ (флаг=true, не забанен, высшая роль)
    PERFORM blacklist_register(v_banops, v_super, 'ops test');
    IF NOT EXISTS (SELECT 1 FROM blacklist WHERE user_id = v_banops) THEN
        RAISE EXCEPTION 'FAIL 13.1: ban не создал запись';
    END IF;
    PERFORM blacklist_delete(v_banops, v_super);
    IF EXISTS (SELECT 1 FROM blacklist WHERE user_id = v_banops) THEN
        RAISE EXCEPTION 'FAIL 13.1b: unban не удалил запись';
    END IF;
    RAISE NOTICE 'PASS 13.1: супер-админ банит/разбанивает — регрессия OK';

    -- banops снова забанен для проверок 13.5-13.7
    PERFORM blacklist_register(v_banops, v_super, 'ops test');

    -- 13.2-13.4 оператор без флага role_can_manage_bans (роль выше цели) -> ошибка
    BEGIN
        PERFORM blacklist_register(v_clean, v_noban, 'x');
        RAISE EXCEPTION 'FAIL 13.2';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%role_can_manage_bans%' THEN
            RAISE EXCEPTION 'FAIL 13.2: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 13.2: ban без role_can_manage_bans -> ошибка (%)', SQLERRM;
    END;
    BEGIN
        PERFORM blacklist_delete(v_clean, v_noban);
        RAISE EXCEPTION 'FAIL 13.3';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%role_can_manage_bans%' THEN
            RAISE EXCEPTION 'FAIL 13.3: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 13.3: unban без role_can_manage_bans -> ошибка (%)', SQLERRM;
    END;
    BEGIN
        PERFORM blacklist_update_reason(v_clean, v_noban, 'x');
        RAISE EXCEPTION 'FAIL 13.4';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%role_can_manage_bans%' THEN
            RAISE EXCEPTION 'FAIL 13.4: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 13.4: blacklist_update_reason без role_can_manage_bans -> ошибка (%)', SQLERRM;
    END;

    -- 13.5-13.7 забаненный оператор (роль выше цели) -> ошибка «заблокирован»
    BEGIN
        PERFORM blacklist_register(v_clean, v_banops, 'x');
        RAISE EXCEPTION 'FAIL 13.5';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%заблокирован%' THEN
            RAISE EXCEPTION 'FAIL 13.5: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 13.5: ban забаненным оператором -> ошибка (%)', SQLERRM;
    END;
    BEGIN
        PERFORM blacklist_delete(v_clean, v_banops);
        RAISE EXCEPTION 'FAIL 13.6';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%заблокирован%' THEN
            RAISE EXCEPTION 'FAIL 13.6: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 13.6: unban забаненным оператором -> ошибка (%)', SQLERRM;
    END;
    BEGIN
        PERFORM blacklist_update_reason(v_clean, v_banops, 'x');
        RAISE EXCEPTION 'FAIL 13.7';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%заблокирован%' THEN
            RAISE EXCEPTION 'FAIL 13.7: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 13.7: blacklist_update_reason забаненным оператором -> ошибка (%)', SQLERRM;
    END;

    -- 13.8 порядок проверок: бан оператора приоритетнее иерархии ролей
    -- (userA забанен, его role_id равна role_id цели -> «заблокирован»,
    -- а не «роль не выше»)
    BEGIN
        PERFORM blacklist_register(v_usera, v_usera, 'x');
        RAISE EXCEPTION 'FAIL 13.8';
    EXCEPTION WHEN OTHERS THEN
        IF SQLERRM LIKE 'FAIL:%' THEN RAISE; END IF;
        IF SQLERRM NOT LIKE '%заблокирован%' THEN
            RAISE EXCEPTION 'FAIL 13.8: %', SQLERRM;
        END IF;
        RAISE NOTICE 'PASS 13.8: бан оператора приоритетнее иерархии ролей';
    END;
END $$;

-- =====================================================================
-- SECTION 14: register не сжигает sequence на дубликатах
-- (фикс холостого роста serial id: INSERT ... WHERE NOT EXISTS перед
-- вставкой; ON CONFLICT DO NOTHING остаётся страховкой от гонки)
-- =====================================================================
\echo '=== SECTION 14: register no sequence burn on duplicates ==='
DO $$
DECLARE
    v_seq_b BIGINT;
    v_seq_a BIGINT;
    v_cnt   INTEGER;
BEGIN
    -- 14.1 games_register
    DELETE FROM games WHERE game_name = 'tst_seq';
    PERFORM games_register('tst_seq');
    SELECT count(*) INTO v_cnt FROM games WHERE game_name = 'tst_seq';
    IF v_cnt <> 1 THEN
        RAISE EXCEPTION 'FAIL 14.1: фикстура не вставлена (строк=%)', v_cnt;
    END IF;
    SELECT last_value INTO v_seq_b FROM games_game_id_seq;
    PERFORM games_register('tst_seq');
    SELECT last_value INTO v_seq_a FROM games_game_id_seq;
    IF v_seq_a <> v_seq_b THEN
        RAISE EXCEPTION 'FAIL 14.1: sequence сгорел на дубликате (% -> %)', v_seq_b, v_seq_a;
    END IF;
    DELETE FROM games WHERE game_name = 'tst_seq';
    RAISE NOTICE 'PASS 14.1: games_register — дубликат не сжигает sequence';

    -- 14.2 items_register (пакетный): дубликаты не сжигают sequence
    DELETE FROM items WHERE game_id = 1 AND external_item_id IN (955001, 955002);
    PERFORM items_register('[[1, 955001, "Seq A"], [1, 955002, "Seq B"]]'::jsonb);
    SELECT count(*) INTO v_cnt FROM items WHERE game_id = 1 AND external_item_id IN (955001, 955002);
    IF v_cnt <> 2 THEN
        RAISE EXCEPTION 'FAIL 14.2: фикстура не вставлена (строк=%)', v_cnt;
    END IF;
    SELECT last_value INTO v_seq_b FROM items_item_id_seq;
    PERFORM items_register('[[1, 955001, "ДРУГОЕ имя"], [1, 955002, "Seq B"]]'::jsonb);
    SELECT last_value INTO v_seq_a FROM items_item_id_seq;
    IF v_seq_a <> v_seq_b THEN
        RAISE EXCEPTION 'FAIL 14.2: sequence сгорел на дубликате (% -> %)', v_seq_b, v_seq_a;
    END IF;
    SELECT count(*) INTO v_cnt FROM items WHERE game_id = 1 AND external_item_id IN (955001, 955002);
    IF v_cnt <> 2 THEN
        RAISE EXCEPTION 'FAIL 14.2: дубликат создал лишние строки (строк=%)', v_cnt;
    END IF;
    DELETE FROM items WHERE game_id = 1 AND external_item_id IN (955001, 955002);
    RAISE NOTICE 'PASS 14.2: items_register — дубликаты не сжигают sequence';

    -- 14.3 items_simple_register (пакетный): дубликаты не сжигают sequence
    DELETE FROM items WHERE game_id = 1 AND external_item_id IN (955003, 955004);
    PERFORM items_simple_register('[[1, 955003], [1, 955004]]'::jsonb);
    SELECT count(*) INTO v_cnt FROM items WHERE game_id = 1 AND external_item_id IN (955003, 955004);
    IF v_cnt <> 2 THEN
        RAISE EXCEPTION 'FAIL 14.3: фикстура не вставлена (строк=%)', v_cnt;
    END IF;
    SELECT last_value INTO v_seq_b FROM items_item_id_seq;
    PERFORM items_simple_register('[[1, 955003], [1, 955004]]'::jsonb);
    SELECT last_value INTO v_seq_a FROM items_item_id_seq;
    IF v_seq_a <> v_seq_b THEN
        RAISE EXCEPTION 'FAIL 14.3: sequence сгорел на дубликате (% -> %)', v_seq_b, v_seq_a;
    END IF;
    DELETE FROM items WHERE game_id = 1 AND external_item_id IN (955003, 955004);
    RAISE NOTICE 'PASS 14.3: items_simple_register — дубликаты не сжигают sequence';

    -- 14.4 languages_register
    DELETE FROM languages WHERE language_code = 'tst_seq';
    PERFORM languages_register('tst_seq', '{"switch": "тест"}'::jsonb);
    SELECT count(*) INTO v_cnt FROM languages WHERE language_code = 'tst_seq';
    IF v_cnt <> 1 THEN
        RAISE EXCEPTION 'FAIL 14.4: фикстура не вставлена (строк=%)', v_cnt;
    END IF;
    SELECT last_value INTO v_seq_b FROM languages_language_id_seq;
    PERFORM languages_register('tst_seq', '{"switch": "другой"}'::jsonb);
    SELECT last_value INTO v_seq_a FROM languages_language_id_seq;
    IF v_seq_a <> v_seq_b THEN
        RAISE EXCEPTION 'FAIL 14.4: sequence сгорел на дубликате (% -> %)', v_seq_b, v_seq_a;
    END IF;
    DELETE FROM languages WHERE language_code = 'tst_seq';
    RAISE NOTICE 'PASS 14.4: languages_register — дубликат не сжигает sequence';

    -- 14.5 languages_simple_register
    DELETE FROM languages WHERE language_code = 'tst_seq2';
    PERFORM languages_simple_register('tst_seq2');
    SELECT count(*) INTO v_cnt FROM languages WHERE language_code = 'tst_seq2';
    IF v_cnt <> 1 THEN
        RAISE EXCEPTION 'FAIL 14.5: фикстура не вставлена (строк=%)', v_cnt;
    END IF;
    SELECT last_value INTO v_seq_b FROM languages_language_id_seq;
    PERFORM languages_simple_register('tst_seq2');
    SELECT last_value INTO v_seq_a FROM languages_language_id_seq;
    IF v_seq_a <> v_seq_b THEN
        RAISE EXCEPTION 'FAIL 14.5: sequence сгорел на дубликате (% -> %)', v_seq_b, v_seq_a;
    END IF;
    DELETE FROM languages WHERE language_code = 'tst_seq2';
    RAISE NOTICE 'PASS 14.5: languages_simple_register — дубликат не сжигает sequence';

    -- 14.6 roles_register (дубликат не применяет флаг и не сжигает sequence)
    DELETE FROM roles WHERE role_name = 'tst_seq';
    PERFORM roles_register('tst_seq', FALSE);
    SELECT count(*) INTO v_cnt FROM roles WHERE role_name = 'tst_seq';
    IF v_cnt <> 1 THEN
        RAISE EXCEPTION 'FAIL 14.6: фикстура не вставлена (строк=%)', v_cnt;
    END IF;
    SELECT last_value INTO v_seq_b FROM roles_role_id_seq;
    PERFORM roles_register('tst_seq', TRUE);
    SELECT last_value INTO v_seq_a FROM roles_role_id_seq;
    IF v_seq_a <> v_seq_b THEN
        RAISE EXCEPTION 'FAIL 14.6: sequence сгорел на дубликате (% -> %)', v_seq_b, v_seq_a;
    END IF;
    DELETE FROM roles WHERE role_name = 'tst_seq';
    RAISE NOTICE 'PASS 14.6: roles_register — дубликат не сжигает sequence';

    -- 14.7 services_register
    DELETE FROM services WHERE service_name = 'tst_seq';
    PERFORM services_register('tst_seq');
    SELECT count(*) INTO v_cnt FROM services WHERE service_name = 'tst_seq';
    IF v_cnt <> 1 THEN
        RAISE EXCEPTION 'FAIL 14.7: фикстура не вставлена (строк=%)', v_cnt;
    END IF;
    SELECT last_value INTO v_seq_b FROM services_service_id_seq;
    PERFORM services_register('tst_seq');
    SELECT last_value INTO v_seq_a FROM services_service_id_seq;
    IF v_seq_a <> v_seq_b THEN
        RAISE EXCEPTION 'FAIL 14.7: sequence сгорел на дубликате (% -> %)', v_seq_b, v_seq_a;
    END IF;
    DELETE FROM services WHERE service_name = 'tst_seq';
    RAISE NOTICE 'PASS 14.7: services_register — дубликат не сжигает sequence';

    -- 14.8 tariffs_register
    DELETE FROM tariffs WHERE tariff_name = 'tst_seq';
    PERFORM tariffs_register('tst_seq', 5, FALSE, FALSE);
    SELECT count(*) INTO v_cnt FROM tariffs WHERE tariff_name = 'tst_seq';
    IF v_cnt <> 1 THEN
        RAISE EXCEPTION 'FAIL 14.8: фикстура не вставлена (строк=%)', v_cnt;
    END IF;
    SELECT last_value INTO v_seq_b FROM tariffs_tariff_id_seq;
    PERFORM tariffs_register('tst_seq', 99, TRUE, TRUE);
    SELECT last_value INTO v_seq_a FROM tariffs_tariff_id_seq;
    IF v_seq_a <> v_seq_b THEN
        RAISE EXCEPTION 'FAIL 14.8: sequence сгорел на дубликате (% -> %)', v_seq_b, v_seq_a;
    END IF;
    DELETE FROM tariffs WHERE tariff_name = 'tst_seq';
    RAISE NOTICE 'PASS 14.8: tariffs_register — дубликат не сжигает sequence';

    -- 14.9 tracking_targets_register
    DELETE FROM tracking_targets WHERE tracking_target_name = 'tst_seq';
    PERFORM tracking_targets_register('tst_seq');
    SELECT count(*) INTO v_cnt FROM tracking_targets WHERE tracking_target_name = 'tst_seq';
    IF v_cnt <> 1 THEN
        RAISE EXCEPTION 'FAIL 14.9: фикстура не вставлена (строк=%)', v_cnt;
    END IF;
    SELECT last_value INTO v_seq_b FROM tracking_targets_tracking_target_id_seq;
    PERFORM tracking_targets_register('tst_seq');
    SELECT last_value INTO v_seq_a FROM tracking_targets_tracking_target_id_seq;
    IF v_seq_a <> v_seq_b THEN
        RAISE EXCEPTION 'FAIL 14.9: sequence сгорел на дубликате (% -> %)', v_seq_b, v_seq_a;
    END IF;
    DELETE FROM tracking_targets WHERE tracking_target_name = 'tst_seq';
    RAISE NOTICE 'PASS 14.9: tracking_targets_register — дубликат не сжигает sequence';

    -- 14.10 users_register (горячий путь: каждый /start)
    DELETE FROM users WHERE service_id = 1 AND external_user_id = 9550001;
    PERFORM users_register(1, 9550001, 'seq_user', 1, 'ru');
    SELECT count(*) INTO v_cnt FROM users WHERE service_id = 1 AND external_user_id = 9550001;
    IF v_cnt <> 1 THEN
        RAISE EXCEPTION 'FAIL 14.10: фикстура не вставлена (строк=%)', v_cnt;
    END IF;
    SELECT last_value INTO v_seq_b FROM users_user_id_seq;
    PERFORM users_register(1, 9550001, 'seq_user_2', 1, 'ru');
    SELECT last_value INTO v_seq_a FROM users_user_id_seq;
    IF v_seq_a <> v_seq_b THEN
        RAISE EXCEPTION 'FAIL 14.10: sequence сгорел на дубликате (% -> %)', v_seq_b, v_seq_a;
    END IF;
    DELETE FROM users WHERE service_id = 1 AND external_user_id = 9550001;
    RAISE NOTICE 'PASS 14.10: users_register — дубликат не сжигает sequence';

    RAISE NOTICE 'SECTION 14: все register не сжигают sequence на дубликатах';
END $$;

-- =====================================================================
-- FINAL: все 38 функций на месте
-- =====================================================================
\echo '=== FINAL ==='
DO $$
DECLARE
    n BIGINT;
BEGIN
    SELECT count(*) INTO n
    FROM pg_proc p JOIN pg_namespace nn ON nn.oid = p.pronamespace
    WHERE nn.nspname = 'public'
      AND p.proname IN (
        'blacklist_register','blacklist_update_reason','blacklist_delete',
        'blacklist_get_users','blacklist_get_users_by_service',
        'games_register','games_delete','games_update_name',
        'items_register','items_simple_register','items_delete','items_update_stats',
        'items_update_hist_min','items_update_hist_max','items_identify_external','items_get_by_name',
        'languages_register','languages_simple_register','languages_update_translation','languages_delete','languages_get_available',
        'notify_subscriptions_register','notify_subscriptions_delete',
        'roles_register','roles_delete',
        'services_register','services_delete',
        'system_data_write','system_data_read','system_data_delete',
        'tariffs_register','tariffs_get_tracking_items_limit','tariffs_get_whole_info','tariffs_update_name','tariffs_delete',
        'tracking_targets_register','tracking_targets_update_name','tracking_targets_delete',
        'users_register','users_update_username','users_update_language','users_update_role_id'
      );
    IF n <> 42 THEN RAISE EXCEPTION 'FAIL: найдено % функций, ожидалось 42', n; END IF;
    RAISE NOTICE '=== ALL TESTS PASSED: 42 функций на месте ===';
END $$;
\echo 'DONE'