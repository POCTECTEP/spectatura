package integration

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	shpostgres "project/shared/postgres"
)

// TestPostgresFunctions покрывает shared/postgres/functions.go против ЖИВОГО
// PostgreSQL: все 42 функций минимум один раз плюс семантика возвратов, NULL,
// массивов и исключений. Тесты создают строки с префиксом zz-func и id
// 99000000x и удаляют их в Cleanup — безопасно для общей базы, но используют
// настоящие бизнес-таблицы (функции работают только с ними).
func TestPostgresFunctions(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	dsn := envOrSkip(t, "TEST_POSTGRES_DSN")
	c, err := shpostgres.NewClient(ctx, dsn, 5)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(c.Close)

	cleanup := func() {
		t.Helper()
		cctx, ccancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer ccancel()
		for _, q := range []string{
			`DELETE FROM users WHERE external_user_id BETWEEN 990000001 AND 990000099`,
			`DELETE FROM items WHERE external_item_id BETWEEN 990000001 AND 990000099`,
			`DELETE FROM languages WHERE language_code LIKE 'zz-func-%'`,
			`DELETE FROM tariffs WHERE tariff_name LIKE 'zz-func-%'`,
			`DELETE FROM roles WHERE role_name LIKE 'zz-func-%'`,
			`DELETE FROM services WHERE service_name LIKE 'zz-func-%'`,
			`DELETE FROM games WHERE game_name LIKE 'zz-func-%'`,
			`DELETE FROM system_data WHERE system_data_key LIKE 'zz-func:%'`,
			`DELETE FROM tracking_targets WHERE tracking_target_name LIKE 'zz-func-%'`,
		} {
			if _, err := c.Exec(cctx, q); err != nil {
				t.Errorf("cleanup %q: %v", q, err)
			}
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	scalarID := func(t *testing.T, sql string, args ...any) int32 {
		t.Helper()
		var id int64
		if err := c.Pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("query id: %v", err)
		}
		return int32(id)
	}

	var user1ID, item1ID int32

	t.Run("languages", func(t *testing.T) {
		if err := c.LanguagesRegister(ctx, "zz-func-ru", map[string]string{"switch": "RU"}); err != nil {
			t.Fatalf("LanguagesRegister: %v", err)
		}
		if err := c.LanguagesRegister(ctx, "zz-func-ru", map[string]string{"switch": "DUB"}); err != nil {
			t.Fatalf("LanguagesRegister duplicate: %v", err)
		}
		var translation string
		err := c.Pool.QueryRow(ctx,
			`SELECT language_translation->>'switch' FROM languages WHERE language_code = 'zz-func-ru'`).Scan(&translation)
		if err != nil || translation != "RU" {
			t.Errorf("duplicate register must be a no-op: translation = %q err=%v, want RU", translation, err)
		}

		if err := c.LanguagesSimpleRegister(ctx, "zz-func-sr"); err != nil {
			t.Fatalf("LanguagesSimpleRegister: %v", err)
		}

		codes, err := c.LanguagesGetAvailable(ctx)
		if err != nil {
			t.Fatalf("LanguagesGetAvailable: %v", err)
		}
		if !slices.Contains(codes, "en") || !slices.Contains(codes, "zz-func-ru") {
			t.Errorf("available = %v, want contains en and zz-func-ru", codes)
		}
		if slices.Contains(codes, "zz-func-sr") {
			t.Errorf("available = %v, must not contain language without translation", codes)
		}

		langID := scalarID(t, `SELECT language_id FROM languages WHERE language_code = 'zz-func-ru'`)
		if err := c.LanguagesUpdateTranslation(ctx, langID, map[string]string{"switch": "RU2"}); err != nil {
			t.Fatalf("LanguagesUpdateTranslation: %v", err)
		}
		err = c.Pool.QueryRow(ctx,
			`SELECT language_translation->>'switch' FROM languages WHERE language_id = $1`, langID).Scan(&translation)
		if err != nil || translation != "RU2" {
			t.Errorf("translation = %q err=%v, want RU2", translation, err)
		}

		srID := scalarID(t, `SELECT language_id FROM languages WHERE language_code = 'zz-func-sr'`)
		if err := c.LanguagesDelete(ctx, srID); err != nil {
			t.Fatalf("LanguagesDelete: %v", err)
		}
	})

	t.Run("games", func(t *testing.T) {
		if err := c.GamesRegister(ctx, "zz-func-game"); err != nil {
			t.Fatalf("GamesRegister: %v", err)
		}
		if err := c.GamesRegister(ctx, "zz-func-game"); err != nil {
			t.Fatalf("GamesRegister duplicate: %v", err)
		}
		gameID := scalarID(t, `SELECT game_id FROM games WHERE game_name = 'zz-func-game'`)

		if err := c.GamesUpdateName(ctx, gameID, "zz-func-game2"); err != nil {
			t.Fatalf("GamesUpdateName: %v", err)
		}
		if err := c.GamesUpdateName(ctx, gameID, "Standoff 2"); err == nil ||
			!strings.Contains(err.Error(), "duplicate key") {
			t.Errorf("GamesUpdateName to taken name = %v, want UNIQUE error", err)
		}
		if err := c.GamesDelete(ctx, gameID); err != nil {
			t.Fatalf("GamesDelete: %v", err)
		}
	})

	t.Run("items", func(t *testing.T) {
		rows := [][]any{{1, 990000001, "zz-func-item"}, {1, 990000002, nil}}
		if err := c.ItemsRegister(ctx, rows); err != nil {
			t.Fatalf("ItemsRegister: %v", err)
		}
		if err := c.ItemsRegister(ctx, rows); err != nil {
			t.Fatalf("ItemsRegister duplicate: %v", err)
		}
		if err := c.ItemsSimpleRegister(ctx, [][]any{{1, 990000003}}); err != nil {
			t.Fatalf("ItemsSimpleRegister: %v", err)
		}

		ids, err := c.ItemsIdentifyExternal(ctx, [][]any{{1, 990000001}, {1, 990000002}, {1, 999999998}})
		if err != nil {
			t.Fatalf("ItemsIdentifyExternal: %v", err)
		}
		if len(ids) != 3 || ids[0] == nil || ids[1] == nil || ids[2] != nil {
			t.Fatalf("identify = %v, want [id id nil] with positions preserved", ids)
		}
		item1ID = *ids[0]

		ids3, err := c.ItemsIdentifyExternal(ctx, [][]any{{1, 990000003}})
		if err != nil || len(ids3) != 1 || ids3[0] == nil {
			t.Fatalf("identify simple-registered item = %v err=%v, want [id]", ids3, err)
		}
		item3ID := *ids3[0]

		if err := c.ItemsUpdateStats(ctx, [][]any{{1, 990000001,
			decimal.RequireFromString("10.50"), decimal.RequireFromString("12.25")}}); err != nil {
			t.Fatalf("ItemsUpdateStats: %v", err)
		}
		if err := c.ItemsUpdateStats(ctx, [][]any{{1, 990000001,
			decimal.RequireFromString("20.50"), decimal.RequireFromString("22.25")}}); err != nil {
			t.Fatalf("ItemsUpdateStats second: %v", err)
		}
		var purchase, previous pgtype.Numeric
		err = c.Pool.QueryRow(ctx,
			`SELECT purchase_price, previous_purchase_price FROM items WHERE item_id = $1`, item1ID).
			Scan(&purchase, &previous)
		if err != nil {
			t.Fatalf("scan prices: %v", err)
		}
		pp, err := purchase.Float64Value()
		if err != nil || !pp.Valid || pp.Float64 != 20.5 {
			t.Errorf("purchase_price = %v err=%v, want 20.5", pp.Float64, err)
		}
		pv, err := previous.Float64Value()
		if err != nil || !pv.Valid || pv.Float64 != 10.5 {
			t.Errorf("previous_purchase_price = %v err=%v, want 10.5 (current must move to previous_*)", pv.Float64, err)
		}

		if err := c.ItemsUpdateStats(ctx, [][]any{{1, 990000099, "1", "2"}}); err != nil {
			t.Errorf("ItemsUpdateStats missing item = %v, want no-op", err)
		}
		if err := c.ItemsUpdateStats(ctx, [][]any{{1, 990000001, "-1", "2"}}); err == nil ||
			!strings.Contains(err.Error(), "violates check") {
			t.Errorf("ItemsUpdateStats negative = %v, want CHECK error", err)
		}

		updatedAt := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
		if err := c.ItemsUpdateHistMin(ctx, [][]any{{1, 990000001, "5", "2026-12-28T00:00:00Z"}}); err != nil {
			t.Fatalf("ItemsUpdateHistMin: %v", err)
		}
		if err := c.ItemsUpdateHistMax(ctx, [][]any{{1, 990000001, "30", nil}}); err != nil {
			t.Fatalf("ItemsUpdateHistMax: %v", err)
		}
		var histMinUpdated time.Time
		err = c.Pool.QueryRow(ctx,
			`SELECT hist_min_updated FROM items WHERE item_id = $1`, item1ID).Scan(&histMinUpdated)
		if err != nil || !histMinUpdated.Equal(updatedAt) {
			t.Errorf("hist_min_updated = %v err=%v, want %v", histMinUpdated, err, updatedAt)
		}
		if err := c.ItemsUpdateHistMin(ctx, [][]any{{1, 990000001, "40", nil}}); err == nil ||
			!strings.Contains(err.Error(), "violates check") {
			t.Errorf("hist_min > hist_max = %v, want CHECK error", err)
		}

		if err := c.ItemsDelete(ctx, []int32{item3ID}); err != nil {
			t.Fatalf("ItemsDelete: %v", err)
		}
		ids, err = c.ItemsIdentifyExternal(ctx, [][]any{{1, 990000003}})
		if err != nil || len(ids) != 1 || ids[0] != nil {
			t.Errorf("identify after delete = %v err=%v, want [nil]", ids, err)
		}

		// ItemsGetByName: мягкий поиск (регистр и кавычки не важны), дубликаты
		if err := c.ItemsRegister(ctx, [][]any{
			{1, 990000004, `"Zz-Func" Case`},
			{1, 990000005, "zz-func case"},
		}); err != nil {
			t.Fatalf("ItemsRegister quoted: %v", err)
		}
		byName, err := c.ItemsGetByName(ctx, "ZZ-FUNC CASE")
		if err != nil {
			t.Fatalf("ItemsGetByName: %v", err)
		}
		var nameRows [][]any
		if err := json.Unmarshal(byName, &nameRows); err != nil {
			t.Fatalf("unmarshal by name %s: %v", byName, err)
		}
		if len(nameRows) != 2 || len(nameRows[0]) != 5 {
			t.Fatalf("by name = %v, want 2 rows of 5 fields", byName)
		}
		item4ID := scalarID(t, `SELECT item_id FROM items WHERE game_id = 1 AND external_item_id = 990000004`)
		if nameRows[0][0] != float64(item4ID) {
			t.Errorf("first match = %v, want item_id %d", nameRows[0][0], item4ID)
		}
		if nameRows[0][1] != nil || nameRows[0][3] != float64(0) {
			t.Errorf("row shape = %v, want [id null null 0 0]", nameRows[0])
		}
		empty, err := c.ItemsGetByName(ctx, "no such item")
		if err != nil {
			t.Fatalf("ItemsGetByName empty: %v", err)
		}
		if string(empty) != "[]" {
			t.Errorf("empty result = %s, want []", empty)
		}
	})

	t.Run("users", func(t *testing.T) {
		if err := c.UsersRegister(ctx, 1, 990000001, nil, nil, "ru"); err != nil {
			t.Fatalf("UsersRegister: %v", err)
		}
		if err := c.UsersRegister(ctx, 1, 990000001, nil, nil, "ru"); err != nil {
			t.Fatalf("UsersRegister duplicate: %v", err)
		}
		var count int
		err := c.Pool.QueryRow(ctx,
			`SELECT count(*) FROM users WHERE service_id = 1 AND external_user_id = 990000001`).Scan(&count)
		if err != nil || count != 1 {
			t.Fatalf("duplicate register must be a no-op: count = %d err=%v, want 1", count, err)
		}
		user1ID = scalarID(t,
			`SELECT user_id FROM users WHERE service_id = 1 AND external_user_id = 990000001`)

		username := "zz-name"
		if err := c.UsersUpdateUsername(ctx, 1, 990000001, &username); err != nil {
			t.Fatalf("UsersUpdateUsername: %v", err)
		}
		var got *string
		err = c.Pool.QueryRow(ctx,
			`SELECT username FROM users WHERE user_id = $1`, user1ID).Scan(&got)
		if err != nil || got == nil || *got != "zz-name" {
			t.Errorf("username = %v err=%v, want zz-name", got, err)
		}

		if err := c.UsersUpdateUsername(ctx, 1, 990000001, nil); err != nil {
			t.Fatalf("UsersUpdateUsername nil: %v", err)
		}
		err = c.Pool.QueryRow(ctx,
			`SELECT username FROM users WHERE user_id = $1`, user1ID).Scan(&got)
		if err != nil || got != nil {
			t.Errorf("username after nil update = %v err=%v, want NULL", got, err)
		}

		if err := c.UsersUpdateLanguage(ctx, 1, 990000001, "zz-func-ru"); err != nil {
			t.Fatalf("UsersUpdateLanguage: %v", err)
		}
		langID := scalarID(t, `SELECT language_id FROM languages WHERE language_code = 'zz-func-ru'`)
		var userLang int64
		err = c.Pool.QueryRow(ctx, `SELECT language_id FROM users WHERE user_id = $1`, user1ID).Scan(&userLang)
		if err != nil || userLang != int64(langID) {
			t.Errorf("language_id = %d err=%v, want %d", userLang, err, langID)
		}

		err = c.UsersUpdateLanguage(ctx, 1, 990000001, "zz-func-xx")
		if err == nil || !strings.Contains(err.Error(), "не найден") {
			t.Errorf("UsersUpdateLanguage unknown code = %v, want not-found error", err)
		}
		if err := c.UsersUpdateLanguage(ctx, 1, 990000099, "zz-func-ru"); err != nil {
			t.Errorf("UsersUpdateLanguage missing user = %v, want no-op", err)
		}

		// UsersUpdateRoleID: обновление роли, no-op и ошибка FK
		if err := c.UsersRegister(ctx, 1, 990000003, nil, nil, "ru"); err != nil {
			t.Fatalf("UsersRegister role victim: %v", err)
		}
		victimID := scalarID(t,
			`SELECT user_id FROM users WHERE service_id = 1 AND external_user_id = 990000003`)
		if err := c.UsersUpdateRoleID(ctx, victimID, 2); err != nil {
			t.Fatalf("UsersUpdateRoleID: %v", err)
		}
		var roleID int64
		err = c.Pool.QueryRow(ctx, `SELECT role_id FROM users WHERE user_id = $1`, victimID).Scan(&roleID)
		if err != nil || roleID != 2 {
			t.Errorf("role_id = %d err=%v, want 2", roleID, err)
		}
		if err := c.UsersUpdateRoleID(ctx, 99999999, 2); err != nil {
			t.Errorf("UsersUpdateRoleID missing user = %v, want no-op", err)
		}
		if err := c.UsersUpdateRoleID(ctx, victimID, 999999); err == nil {
			t.Error("UsersUpdateRoleID unknown role = nil, want FK error")
		}
	})

	t.Run("blacklist and subscriptions", func(t *testing.T) {
		if err := c.RolesRegister(ctx, "zz-func-admin", true); err != nil {
			t.Fatalf("RolesRegister: %v", err)
		}
		adminRoleID := scalarID(t, `SELECT role_id FROM roles WHERE role_name = 'zz-func-admin'`)
		if err := c.UsersRegister(ctx, 1, 990000002, nil, nil, "ru"); err != nil {
			t.Fatalf("UsersRegister admin: %v", err)
		}
		if _, err := c.Exec(ctx, `UPDATE users SET role_id = $1 WHERE service_id = 1 AND external_user_id = 990000002`,
			adminRoleID); err != nil {
			t.Fatalf("assign admin role: %v", err)
		}
		adminID := scalarID(t,
			`SELECT user_id FROM users WHERE service_id = 1 AND external_user_id = 990000002`)

		reason := "zz reason"
		if err := c.BlacklistRegister(ctx, user1ID, adminID, &reason); err != nil {
			t.Fatalf("BlacklistRegister: %v", err)
		}
		var gotReason string
		err := c.Pool.QueryRow(ctx, `SELECT ban_reason FROM blacklist WHERE user_id = $1`, user1ID).Scan(&gotReason)
		if err != nil || gotReason != "zz reason" {
			t.Fatalf("ban_reason = %q err=%v, want zz reason", gotReason, err)
		}

		if err := c.BlacklistRegister(ctx, adminID, adminID, nil); err == nil || !strings.Contains(err.Error(), "недостаточно прав") {
			t.Errorf("BlacklistRegister self = %v, want rights error", err)
		}

		_, err = c.NotifySubscriptionsRegister(ctx, 1, 990000001, 1, 990000001, 1, nil)
		if err == nil || !strings.Contains(err.Error(), "заблокирован") {
			t.Errorf("register for banned = %v, want banned error", err)
		}
		err = c.NotifySubscriptionsDelete(ctx, 1, 990000001, 1, 990000001)
		if err == nil || !strings.Contains(err.Error(), "заблокирован") {
			t.Errorf("delete for banned = %v, want banned error", err)
		}
		err = c.UsersUpdateLanguage(ctx, 1, 990000001, "zz-func-ru")
		if err == nil || !strings.Contains(err.Error(), "заблокирован") {
			t.Errorf("update language for banned = %v, want banned error", err)
		}
		bannedName := "zz-banned-name"
		if err := c.UsersUpdateUsername(ctx, 1, 990000001, &bannedName); err != nil {
			t.Errorf("UsersUpdateUsername for banned = %v, must be allowed", err)
		}

		reason2 := "zz reason2"
		if err := c.BlacklistUpdateReason(ctx, user1ID, adminID, &reason2); err != nil {
			t.Fatalf("BlacklistUpdateReason: %v", err)
		}
		err = c.Pool.QueryRow(ctx, `SELECT ban_reason FROM blacklist WHERE user_id = $1`, user1ID).Scan(&gotReason)
		if err != nil || gotReason != "zz reason2" {
			t.Errorf("ban_reason = %q err=%v, want zz reason2", gotReason, err)
		}

		// blacklist_get_users: группировка по сервисам и проверки оператора
		// (user1 забанен с причиной zz reason2)
		bannedUsersByService, err := c.BlacklistGetUsers(ctx, adminID)
		if err != nil {
			t.Fatalf("BlacklistGetUsers: %v", err)
		}
		var grouped map[string][]int64
		if err := json.Unmarshal(bannedUsersByService, &grouped); err != nil {
			t.Fatalf("unmarshal get_users %s: %v", bannedUsersByService, err)
		}
		if !slices.Contains(grouped["1"], int64(990000001)) {
			t.Errorf("get_users service 1 = %v, want contains 990000001", grouped)
		}
		if _, err := c.BlacklistGetUsers(ctx, user1ID); err == nil ||
			!strings.Contains(err.Error(), "заблокирован") {
			t.Errorf("get_users as banned user = %v, want banned error", err)
		}
		bannedIDs, err := c.BlacklistGetUsersByService(ctx, adminID, 1)
		if err != nil {
			t.Fatalf("BlacklistGetUsersByService: %v", err)
		}
		if !slices.Contains(bannedIDs, int64(990000001)) {
			t.Errorf("get_users_by_service = %v, want contains 990000001", bannedIDs)
		}
		if _, err := c.BlacklistGetUsersByService(ctx, user1ID, 1); err == nil ||
			!strings.Contains(err.Error(), "заблокирован") {
			t.Errorf("get_users_by_service as banned user = %v, want banned error", err)
		}

		if err := c.BlacklistDelete(ctx, user1ID, adminID); err != nil {
			t.Fatalf("BlacklistDelete: %v", err)
		}
		var banned int
		err = c.Pool.QueryRow(ctx, `SELECT count(*) FROM blacklist WHERE user_id = $1`, user1ID).Scan(&banned)
		if err != nil || banned != 0 {
			t.Fatalf("blacklist after unban = %d err=%v, want 0", banned, err)
		}

		// Новая вставка: Monitor (target 1) — preferred_price принудительно NULL, возврат nil.
		monitorPrice := decimal.RequireFromString("5")
		name, err := c.NotifySubscriptionsRegister(ctx, 1, 990000001, 1, 990000001, 1, &monitorPrice)
		if err != nil {
			t.Fatalf("NotifySubscriptionsRegister new: %v", err)
		}
		if name != nil {
			t.Errorf("new insert returned %q, want nil", *name)
		}
		var preferred pgtype.Numeric
		var target int64
		err = c.Pool.QueryRow(ctx,
			`SELECT preferred_price, tracking_target_id FROM notify_subscriptions WHERE user_id = $1`, user1ID).
			Scan(&preferred, &target)
		if err != nil || preferred.Valid || target != 1 {
			t.Fatalf("subscription after Monitor register = valid:%v target %d err=%v, want NULL price and target 1",
				preferred.Valid, target, err)
		}

		// Перезапись: Sale (target 2) с ценой — возврат item_name.
		salePrice := decimal.RequireFromString("100")
		name, err = c.NotifySubscriptionsRegister(ctx, 1, 990000001, 1, 990000001, 2, &salePrice)
		if err != nil {
			t.Fatalf("NotifySubscriptionsRegister overwrite: %v", err)
		}
		if name == nil || *name != "zz-func-item" {
			t.Fatalf("overwrite returned %v, want item_name zz-func-item", name)
		}

		_, err = c.NotifySubscriptionsRegister(ctx, 1, 990000001, 1, 990000001, 2, nil)
		if err == nil || !strings.Contains(err.Error(), "preferred_price обязателен") {
			t.Errorf("Sale without price = %v, want required error", err)
		}
		_, err = c.NotifySubscriptionsRegister(ctx, 1, 990000099, 1, 990000001, 1, nil)
		if err == nil || !strings.Contains(err.Error(), "не найден") {
			t.Errorf("register unknown user = %v, want not-found error", err)
		}
		_, err = c.NotifySubscriptionsRegister(ctx, 1, 990000001, 1, 999999998, 1, nil)
		if err == nil || !strings.Contains(err.Error(), "не найден") {
			t.Errorf("register unknown item = %v, want not-found error", err)
		}

		if err := c.ItemsDelete(ctx, []int32{item1ID}); err == nil || !strings.Contains(err.Error(), "violates foreign key") {
			t.Errorf("ItemsDelete subscribed item = %v, want FK RESTRICT error", err)
		}

		if err := c.NotifySubscriptionsDelete(ctx, 1, 990000001, 1, 990000001); err != nil {
			t.Fatalf("NotifySubscriptionsDelete: %v", err)
		}
		var count int
		err = c.Pool.QueryRow(ctx,
			`SELECT count(*) FROM notify_subscriptions WHERE user_id = $1`, user1ID).Scan(&count)
		if err != nil || count != 0 {
			t.Fatalf("subscriptions after delete = %d err=%v, want 0", count, err)
		}
	})

	t.Run("system_data", func(t *testing.T) {
		if err := c.SystemDataWrite(ctx, "zz-func:key", map[string]any{"a": 1}); err != nil {
			t.Fatalf("SystemDataWrite: %v", err)
		}
		raw, err := c.SystemDataRead(ctx, "zz-func:key")
		if err != nil {
			t.Fatalf("SystemDataRead: %v", err)
		}
		var value map[string]any
		if err := json.Unmarshal(raw, &value); err != nil || value["a"] != float64(1) {
			t.Fatalf("system_data value = %s err=%v, want {a:1}", raw, err)
		}

		if err := c.SystemDataWrite(ctx, "zz-func:key", map[string]any{"b": true}); err != nil {
			t.Fatalf("SystemDataWrite overwrite: %v", err)
		}
		raw, err = c.SystemDataRead(ctx, "zz-func:key")
		if err != nil {
			t.Fatalf("SystemDataRead after overwrite: %v", err)
		}
		value = nil
		if err := json.Unmarshal(raw, &value); err != nil || value["b"] != true {
			t.Fatalf("system_data after overwrite = %s err=%v, want {b:true}", raw, err)
		}

		raw, err = c.SystemDataRead(ctx, "zz-func:missing")
		if err != nil || raw != nil {
			t.Errorf("SystemDataRead missing = %v err=%v, want nil nil", raw, err)
		}

		if err := c.SystemDataDelete(ctx, "zz-func:key"); err != nil {
			t.Fatalf("SystemDataDelete: %v", err)
		}
		if err := c.SystemDataDelete(ctx, "zz-func:key"); err != nil {
			t.Errorf("SystemDataDelete missing = %v, want no-op", err)
		}
		raw, err = c.SystemDataRead(ctx, "zz-func:key")
		if err != nil || raw != nil {
			t.Errorf("SystemDataRead after delete = %v err=%v, want nil nil", raw, err)
		}
	})

	t.Run("tariffs", func(t *testing.T) {
		if err := c.TariffsRegister(ctx, "zz-func-tariff", 7, true, false); err != nil {
			t.Fatalf("TariffsRegister: %v", err)
		}
		if err := c.TariffsRegister(ctx, "zz-func-tariff", 9, true, false); err != nil {
			t.Fatalf("TariffsRegister duplicate: %v", err)
		}
		tariffID := scalarID(t, `SELECT tariff_id FROM tariffs WHERE tariff_name = 'zz-func-tariff'`)

		limit, err := c.TariffsGetTrackingItemsLimit(ctx, tariffID)
		if err != nil || limit == nil || *limit != 7 {
			t.Fatalf("limit = %v err=%v, want 7 (duplicate must not overwrite)", limit, err)
		}
		limit, err = c.TariffsGetTrackingItemsLimit(ctx, 999999)
		if err != nil || limit != nil {
			t.Errorf("limit missing = %v err=%v, want nil nil", limit, err)
		}

		raw, err := c.TariffsGetWholeInfo(ctx, tariffID)
		if err != nil {
			t.Fatalf("TariffsGetWholeInfo: %v", err)
		}
		var info map[string]any
		if err := json.Unmarshal(raw, &info); err != nil {
			t.Fatalf("unmarshal whole info: %v", err)
		}
		if info["tariff_tracking_items_limit"] != float64(7) ||
			info["tariff_include_user_caching"] != true ||
			info["tariff_include_priority_notification"] != false {
			t.Errorf("whole info = %s, want limit 7, caching true, priority false", raw)
		}
		raw, err = c.TariffsGetWholeInfo(ctx, 999999)
		if err != nil || raw != nil {
			t.Errorf("whole info missing = %v err=%v, want nil nil", raw, err)
		}

		if err := c.TariffsRegister(ctx, "zz-func-bad", 0, false, false); err == nil ||
			!strings.Contains(err.Error(), "violates check") {
			t.Errorf("TariffsRegister limit 0 = %v, want CHECK error", err)
		}

		if err := c.TariffsUpdateName(ctx, tariffID, "zz-func-tariff2"); err != nil {
			t.Fatalf("TariffsUpdateName: %v", err)
		}
		if err := c.TariffsDelete(ctx, tariffID); err != nil {
			t.Fatalf("TariffsDelete: %v", err)
		}
	})

	t.Run("roles services tracking_targets", func(t *testing.T) {
		if err := c.RolesRegister(ctx, "zz-func-role", false); err != nil {
			t.Fatalf("RolesRegister: %v", err)
		}
		roleID := scalarID(t, `SELECT role_id FROM roles WHERE role_name = 'zz-func-role'`)
		if err := c.RolesDelete(ctx, roleID); err != nil {
			t.Fatalf("RolesDelete: %v", err)
		}

		if err := c.ServicesRegister(ctx, "zz-func-service"); err != nil {
			t.Fatalf("ServicesRegister: %v", err)
		}
		serviceID := scalarID(t, `SELECT service_id FROM services WHERE service_name = 'zz-func-service'`)
		if err := c.ServicesDelete(ctx, serviceID); err != nil {
			t.Fatalf("ServicesDelete: %v", err)
		}

		if err := c.TrackingTargetsRegister(ctx, "zz-func-target"); err != nil {
			t.Fatalf("TrackingTargetsRegister: %v", err)
		}
		targetID := scalarID(t, `SELECT tracking_target_id FROM tracking_targets WHERE tracking_target_name = 'zz-func-target'`)
		if err := c.TrackingTargetsUpdateName(ctx, targetID, "zz-func-target2"); err != nil {
			t.Fatalf("TrackingTargetsUpdateName: %v", err)
		}
		if err := c.TrackingTargetsDelete(ctx, targetID); err != nil {
			t.Fatalf("TrackingTargetsDelete: %v", err)
		}
	})
}
