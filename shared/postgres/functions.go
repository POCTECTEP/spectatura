package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"
)

// jsonbParam сериализует значение в параметр JSONB.
func jsonbParam(value any) ([]byte, error) {
	serialized, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("postgres: сериализовать JSONB-параметр: %w", err)
	}
	return serialized, nil
}

// numericParam преобразует цену в параметр NUMERIC; nil — SQL NULL.
func numericParam(value *decimal.Decimal) (any, error) {
	if value == nil {
		return nil, nil
	}
	var numeric pgtype.Numeric
	if err := numeric.Scan(value.String()); err != nil {
		return nil, fmt.Errorf("postgres: преобразовать цену %q в numeric: %w", value.String(), err)
	}
	return numeric, nil
}

// BlacklistRegister добавляет запись в blacklist. Оператор (operatorUserID)
// должен не состоять в blacklist, иметь роль с role_can_manage_bans и role_id
// строго выше роли цели. Цель уже в blacklist — no-op.
func (c *Client) BlacklistRegister(ctx context.Context, userID, operatorUserID int32, reason *string) error {
	_, err := c.Exec(ctx, "SELECT public.blacklist_register($1, $2, $3)", userID, operatorUserID, reason)
	return err
}

// BlacklistUpdateReason обновляет причину блокировки; проверки оператора — как
// в BlacklistRegister. Цели нет в blacklist — no-op.
func (c *Client) BlacklistUpdateReason(ctx context.Context, userID, operatorUserID int32, reason *string) error {
	_, err := c.Exec(ctx, "SELECT public.blacklist_update_reason($1, $2, $3)", userID, operatorUserID, reason)
	return err
}

// BlacklistDelete удаляет запись из blacklist; проверки оператора — как в
// BlacklistRegister. Цели нет в blacklist — no-op.
func (c *Client) BlacklistDelete(ctx context.Context, userID, operatorUserID int32) error {
	_, err := c.Exec(ctx, "SELECT public.blacklist_delete($1, $2)", userID, operatorUserID)
	return err
}

// BlacklistGetUsers возвращает забаненных по сервисам: {"<service_id>":
// [<external_user_id>, ...], ...}; сервисы без банов в объект не попадают.
// Оператор проверяется на право чтения (существует, не забанен, роль с
// role_can_manage_bans), в выборке не участвует.
func (c *Client) BlacklistGetUsers(ctx context.Context, operatorUserID int32) (json.RawMessage, error) {
	var result json.RawMessage
	if err := c.Pool.QueryRow(ctx, "SELECT public.blacklist_get_users($1)", operatorUserID).Scan(&result); err != nil {
		return nil, err
	}
	return result, nil
}

// BlacklistGetUsersByService возвращает external_user_id всех забаненных
// пользователей сервиса; забаненных нет — пустой срез. Оператор проверяется
// на право чтения — как в BlacklistGetUsers.
func (c *Client) BlacklistGetUsersByService(ctx context.Context, operatorUserID, serviceID int32) ([]int64, error) {
	var ids []int64
	if err := c.Pool.QueryRow(ctx, "SELECT public.blacklist_get_users_by_service($1, $2)", operatorUserID, serviceID).Scan(&ids); err != nil {
		return nil, err
	}
	return ids, nil
}

// GamesRegister добавляет игру; дубликат имени — no-op.
func (c *Client) GamesRegister(ctx context.Context, gameName string) error {
	_, err := c.Exec(ctx, "SELECT public.games_register($1)", gameName)
	return err
}

// GamesDelete удаляет игру; нет игры — no-op. Игры с предметами удалить нельзя
// (FK RESTRICT — ошибка).
func (c *Client) GamesDelete(ctx context.Context, gameID int32) error {
	_, err := c.Exec(ctx, "SELECT public.games_delete($1)", gameID)
	return err
}

// GamesUpdateName переименовывает игру; нет игры — no-op. Занятое имя — ошибка
// UNIQUE.
func (c *Client) GamesUpdateName(ctx context.Context, gameID int32, gameName string) error {
	_, err := c.Exec(ctx, "SELECT public.games_update_name($1, $2)", gameID, gameName)
	return err
}

// ItemsRegister добавляет предметы: JSON-массив [[game_id, external_item_id,
// item_name], ...]; дубликаты (game_id, external_item_id) — no-op, item_name
// может быть null.
func (c *Client) ItemsRegister(ctx context.Context, items any) error {
	payload, err := jsonbParam(items)
	if err != nil {
		return err
	}
	_, err = c.Exec(ctx, "SELECT public.items_register($1)", payload)
	return err
}

// ItemsSimpleRegister добавляет предметы без имён: JSON-массив
// [[game_id, external_item_id], ...]; item_name остаётся NULL. Дубликаты — no-op.
func (c *Client) ItemsSimpleRegister(ctx context.Context, items any) error {
	payload, err := jsonbParam(items)
	if err != nil {
		return err
	}
	_, err = c.Exec(ctx, "SELECT public.items_simple_register($1)", payload)
	return err
}

// ItemsDelete удаляет предметы: JSON-массив [item_id, ...]; нет предмета — no-op.
// Предметы с активными подписками удалить нельзя (FK RESTRICT — ошибка).
func (c *Client) ItemsDelete(ctx context.Context, itemIDs any) error {
	payload, err := jsonbParam(itemIDs)
	if err != nil {
		return err
	}
	_, err = c.Exec(ctx, "SELECT public.items_delete($1)", payload)
	return err
}

// ItemsUpdateStats обновляет цены: JSON-массив [[game_id, external_item_id,
// purchase_price, sale_price], ...]; текущие цены переносятся в previous_*.
// Нет предмета — no-op; цены могут быть null; отрицательные — ошибка CHECK.
func (c *Client) ItemsUpdateStats(ctx context.Context, items any) error {
	payload, err := jsonbParam(items)
	if err != nil {
		return err
	}
	_, err = c.Exec(ctx, "SELECT public.items_update_stats($1)", payload)
	return err
}

// ItemsUpdateHistMin обновляет исторический минимум: JSON-массив
// [[game_id, external_item_id, hist_min, hist_min_updated], ...];
// hist_min_updated — строка ISO 8601 или null. Нет предмета — no-op;
// hist_min > hist_max — ошибка CHECK.
func (c *Client) ItemsUpdateHistMin(ctx context.Context, items any) error {
	payload, err := jsonbParam(items)
	if err != nil {
		return err
	}
	_, err = c.Exec(ctx, "SELECT public.items_update_hist_min($1)", payload)
	return err
}

// ItemsUpdateHistMax обновляет исторический максимум: JSON-массив
// [[game_id, external_item_id, hist_max, hist_max_updated], ...];
// hist_max_updated — строка ISO 8601 или null. Нет предмета — no-op;
// hist_max < hist_min — ошибка CHECK.
func (c *Client) ItemsUpdateHistMax(ctx context.Context, items any) error {
	payload, err := jsonbParam(items)
	if err != nil {
		return err
	}
	_, err = c.Exec(ctx, "SELECT public.items_update_hist_max($1)", payload)
	return err
}

// ItemsIdentifyExternal идентифицирует предметы по парам (game_id,
// external_item_id): JSON-массив [[game_id, external_item_id], ...]. Возвращает
// item_id в том же порядке, что и вход; элемент nil — пара не найдена.
func (c *Client) ItemsIdentifyExternal(ctx context.Context, items any) ([]*int32, error) {
	payload, err := jsonbParam(items)
	if err != nil {
		return nil, err
	}
	var ids []*int32
	if err := c.Pool.QueryRow(ctx, "SELECT public.items_identify_external($1)", payload).Scan(&ids); err != nil {
		return nil, err
	}
	return ids, nil
}

// ItemsGetByName возвращает совпадения по мягкому имени (нижний регистр, без
// кавычек): [[item_id, purchase_price, sale_price, purchases_count,
// sales_count], ...]; совпадений нет — пустой массив.
func (c *Client) ItemsGetByName(ctx context.Context, itemName string) (json.RawMessage, error) {
	var result json.RawMessage
	if err := c.Pool.QueryRow(ctx, "SELECT public.items_get_by_name($1)", itemName).Scan(&result); err != nil {
		return nil, err
	}
	return result, nil
}

// LanguagesRegister добавляет язык с переводом (JSON-объект); дубликат кода —
// no-op, перевод не перезаписывается. SQL NULL-перевод ставит
// LanguagesSimpleRegister.
func (c *Client) LanguagesRegister(ctx context.Context, languageCode string, translation any) error {
	payload, err := jsonbParam(translation)
	if err != nil {
		return err
	}
	_, err = c.Exec(ctx, "SELECT public.languages_register($1, $2)", languageCode, payload)
	return err
}

// LanguagesSimpleRegister добавляет язык без перевода (translation — SQL NULL);
// дубликат кода — no-op.
func (c *Client) LanguagesSimpleRegister(ctx context.Context, languageCode string) error {
	_, err := c.Exec(ctx, "SELECT public.languages_simple_register($1)", languageCode)
	return err
}

// LanguagesUpdateTranslation обновляет перевод; нет языка — no-op.
func (c *Client) LanguagesUpdateTranslation(ctx context.Context, languageID int32, translation any) error {
	payload, err := jsonbParam(translation)
	if err != nil {
		return err
	}
	_, err = c.Exec(ctx, "SELECT public.languages_update_translation($1, $2)", languageID, payload)
	return err
}

// LanguagesDelete удаляет язык; нет языка — no-op. Удаление языка по умолчанию,
// на которого ссылаются пользователи, приводит к ошибке FK.
func (c *Client) LanguagesDelete(ctx context.Context, languageID int32) error {
	_, err := c.Exec(ctx, "SELECT public.languages_delete($1)", languageID)
	return err
}

// LanguagesGetAvailable возвращает коды языков, у которых перевод задан,
// отсортированные по коду; подходящих языков нет — пустой срез.
func (c *Client) LanguagesGetAvailable(ctx context.Context) ([]string, error) {
	var codes []string
	if err := c.Pool.QueryRow(ctx, "SELECT public.languages_get_available()").Scan(&codes); err != nil {
		return nil, err
	}
	return codes, nil
}

// NotifySubscriptionsRegister оформляет или обновляет подписку (upsert по
// паре пользователь+предмет). Возвращает item_name при ПЕРЕЗАПИСИ существующей
// подписки (nil — если у предмета нет имени) и nil при новой вставке.
// Для Monitor (trackingTargetID=1) preferred_price принудительно NULL; для
// Sale/Purchase (2/3) preferred_price обязателен. Ошибки: пользователь или
// предмет не найдены, пользователь заблокирован. При достижении лимита тарифа
// самая старая подписка пользователя удаляется.
func (c *Client) NotifySubscriptionsRegister(ctx context.Context, serviceID int32, externalUserID int64,
	gameID int32, externalItemID int64, trackingTargetID int32, preferredPrice *decimal.Decimal) (*string, error) {
	price, err := numericParam(preferredPrice)
	if err != nil {
		return nil, err
	}

	var itemName *string
	err = c.Pool.QueryRow(ctx,
		"SELECT public.notify_subscriptions_register($1, $2, $3, $4, $5, $6)",
		serviceID, externalUserID, gameID, externalItemID, trackingTargetID, price).Scan(&itemName)
	if err != nil {
		return nil, err
	}
	return itemName, nil
}

// NotifySubscriptionsDelete удаляет подписку; пользователь или предмет не
// найдены — no-op. Заблокированному пользователю подписки не удаляем — ошибка.
func (c *Client) NotifySubscriptionsDelete(ctx context.Context, serviceID int32, externalUserID int64,
	gameID int32, externalItemID int64) error {
	_, err := c.Exec(ctx, "SELECT public.notify_subscriptions_delete($1, $2, $3, $4)",
		serviceID, externalUserID, gameID, externalItemID)
	return err
}

// RolesRegister добавляет роль; дубликат имени — no-op.
func (c *Client) RolesRegister(ctx context.Context, roleName string, canManageBans bool) error {
	_, err := c.Exec(ctx, "SELECT public.roles_register($1, $2)", roleName, canManageBans)
	return err
}

// RolesDelete удаляет роль; нет роли — no-op. Удаление роли по умолчанию, на
// которую ссылаются пользователи, приводит к ошибке FK.
func (c *Client) RolesDelete(ctx context.Context, roleID int32) error {
	_, err := c.Exec(ctx, "SELECT public.roles_delete($1)", roleID)
	return err
}

// ServicesRegister добавляет сервис; дубликат имени — no-op.
func (c *Client) ServicesRegister(ctx context.Context, serviceName string) error {
	_, err := c.Exec(ctx, "SELECT public.services_register($1)", serviceName)
	return err
}

// ServicesDelete удаляет сервис; нет сервиса — no-op. Сервисы с пользователями
// удалить нельзя (FK RESTRICT — ошибка).
func (c *Client) ServicesDelete(ctx context.Context, serviceID int32) error {
	_, err := c.Exec(ctx, "SELECT public.services_delete($1)", serviceID)
	return err
}

// SystemDataWrite записывает значение в system_data (upsert по ключу).
func (c *Client) SystemDataWrite(ctx context.Context, key string, value any) error {
	payload, err := jsonbParam(value)
	if err != nil {
		return err
	}
	_, err = c.Exec(ctx, "SELECT public.system_data_write($1, $2)", key, payload)
	return err
}

// SystemDataRead читает значение из system_data; ключ не найден — nil.
func (c *Client) SystemDataRead(ctx context.Context, key string) (json.RawMessage, error) {
	var value json.RawMessage
	if err := c.Pool.QueryRow(ctx, "SELECT public.system_data_read($1)", key).Scan(&value); err != nil {
		return nil, err
	}
	return value, nil
}

// SystemDataDelete удаляет запись из system_data; нет ключа — no-op.
func (c *Client) SystemDataDelete(ctx context.Context, key string) error {
	_, err := c.Exec(ctx, "SELECT public.system_data_delete($1)", key)
	return err
}

// TariffsRegister добавляет тариф; дубликат имени — no-op. limit <= 0 — ошибка
// CHECK.
func (c *Client) TariffsRegister(ctx context.Context, tariffName string, trackingItemsLimit int32,
	includeUserCaching, includePriorityNotification bool) error {
	_, err := c.Exec(ctx, "SELECT public.tariffs_register($1, $2, $3, $4)",
		tariffName, trackingItemsLimit, includeUserCaching, includePriorityNotification)
	return err
}

// TariffsGetTrackingItemsLimit возвращает лимит предметов по тарифу; тариф не
// найден — nil.
func (c *Client) TariffsGetTrackingItemsLimit(ctx context.Context, tariffID int32) (*int32, error) {
	var limit *int32
	if err := c.Pool.QueryRow(ctx, "SELECT public.tariffs_get_tracking_items_limit($1)", tariffID).Scan(&limit); err != nil {
		return nil, err
	}
	return limit, nil
}

// TariffsGetWholeInfo возвращает информацию о тарифе:
// {"tariff_tracking_items_limit": N, "tariff_include_user_caching": bool,
// "tariff_include_priority_notification": bool}; тариф не найден — nil.
func (c *Client) TariffsGetWholeInfo(ctx context.Context, tariffID int32) (json.RawMessage, error) {
	var info json.RawMessage
	if err := c.Pool.QueryRow(ctx, "SELECT public.tariffs_get_whole_info($1)", tariffID).Scan(&info); err != nil {
		return nil, err
	}
	return info, nil
}

// TariffsUpdateName переименовывает тариф; нет тарифа — no-op. Занятое имя —
// ошибка UNIQUE.
func (c *Client) TariffsUpdateName(ctx context.Context, tariffID int32, tariffName string) error {
	_, err := c.Exec(ctx, "SELECT public.tariffs_update_name($1, $2)", tariffID, tariffName)
	return err
}

// TariffsDelete удаляет тариф; нет тарифа — no-op. Удаление тарифа по умолчанию,
// на который ссылаются пользователи, приводит к ошибке FK.
func (c *Client) TariffsDelete(ctx context.Context, tariffID int32) error {
	_, err := c.Exec(ctx, "SELECT public.tariffs_delete($1)", tariffID)
	return err
}

// TrackingTargetsRegister добавляет цель отслеживания; дубликат имени — no-op.
func (c *Client) TrackingTargetsRegister(ctx context.Context, name string) error {
	_, err := c.Exec(ctx, "SELECT public.tracking_targets_register($1)", name)
	return err
}

// TrackingTargetsUpdateName переименовывает цель; нет цели — no-op. Занятое
// имя — ошибка UNIQUE.
func (c *Client) TrackingTargetsUpdateName(ctx context.Context, targetID int32, name string) error {
	_, err := c.Exec(ctx, "SELECT public.tracking_targets_update_name($1, $2)", targetID, name)
	return err
}

// TrackingTargetsDelete удаляет цель; нет цели — no-op. Цели с активными
// подписками удалить нельзя (FK RESTRICT — ошибка).
func (c *Client) TrackingTargetsDelete(ctx context.Context, targetID int32) error {
	_, err := c.Exec(ctx, "SELECT public.tracking_targets_delete($1)", targetID)
	return err
}

// UsersRegister добавляет пользователя; дубликат (service_id,
// external_user_id) — no-op. languageID nil подставляется как 1 (DEFAULT
// колонки users.language_id — английский); username может быть nil.
func (c *Client) UsersRegister(ctx context.Context, serviceID int32, externalUserID int64,
	username *string, languageID *int32, truthLanguage string) error {
	_, err := c.Exec(ctx, "SELECT public.users_register($1, $2, $3, $4, $5)",
		serviceID, externalUserID, username, languageID, truthLanguage)
	return err
}

// UsersUpdateUsername обновляет имя пользователя; username может быть nil.
// Пользователь не найден — no-op. Забаненному обновление РАЗРЕШЕНО.
func (c *Client) UsersUpdateUsername(ctx context.Context, serviceID int32, externalUserID int64,
	username *string) error {
	_, err := c.Exec(ctx, "SELECT public.users_update_username($1, $2, $3)",
		serviceID, externalUserID, username)
	return err
}

// UsersUpdateLanguage обновляет язык пользователя по коду; код не найден —
// ошибка. Пользователь не найден — no-op. Забаненному смена языка запрещена —
// ошибка.
func (c *Client) UsersUpdateLanguage(ctx context.Context, serviceID int32, externalUserID int64,
	languageCode string) error {
	_, err := c.Exec(ctx, "SELECT public.users_update_language($1, $2, $3)",
		serviceID, externalUserID, languageCode)
	return err
}

// UsersUpdateRoleID обновляет роль пользователя; проверок нет (доверенный
// внутренний контекст). Цели нет — no-op.
func (c *Client) UsersUpdateRoleID(ctx context.Context, userID, roleID int32) error {
	_, err := c.Exec(ctx, "SELECT public.users_update_role_id($1, $2)", userID, roleID)
	return err
}
