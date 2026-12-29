package api

import (
	"time"

	"github.com/shopspring/decimal"
)

// ========== postgres: users / blacklist ==========

type usersRegisterRequest struct {
	ServiceID      int32   `json:"service_id"`
	ExternalUserID int64   `json:"external_user_id"`
	Username       *string `json:"username"`
	LanguageID     *int32  `json:"language_id"`
	TruthLanguage  string  `json:"truth_language"`
}

type blacklistRegisterRequest struct {
	UserID         int32   `json:"user_id"`
	OperatorUserID int32   `json:"operator_user_id"`
	BanReason      *string `json:"ban_reason"`
}

type blacklistDeleteRequest struct {
	UserID         int32 `json:"user_id"`
	OperatorUserID int32 `json:"operator_user_id"`
}

type blacklistUpdateReasonRequest struct {
	UserID         int32   `json:"user_id"`
	OperatorUserID int32   `json:"operator_user_id"`
	BanReason      *string `json:"ban_reason"`
}

type blacklistGetUsersRequest struct {
	OperatorUserID int32 `json:"operator_user_id"`
}

type blacklistGetUsersByServiceRequest struct {
	OperatorUserID int32 `json:"operator_user_id"`
	ServiceID      int32 `json:"service_id"`
}

type usersUpdateUsernameRequest struct {
	ServiceID      int32   `json:"service_id"`
	ExternalUserID int64   `json:"external_user_id"`
	Username       *string `json:"username"`
}

type usersUpdateLanguageRequest struct {
	ServiceID      int32  `json:"service_id"`
	ExternalUserID int64  `json:"external_user_id"`
	LanguageCode   string `json:"language_code"`
}

type usersUpdateRoleIDRequest struct {
	UserID int32 `json:"user_id"`
	RoleID int32 `json:"role_id"`
}

// ========== postgres: games ==========

type gamesRegisterRequest struct {
	GameName string `json:"game_name"`
}

type gameIDRequest struct {
	GameID int32 `json:"game_id"`
}

type gamesUpdateNameRequest struct {
	GameID   int32  `json:"game_id"`
	GameName string `json:"game_name"`
}

// ========== postgres: items ==========

type itemsPayloadRequest struct {
	Items any `json:"items"`
}

type itemsDeleteRequest struct {
	ItemIDs any `json:"item_ids"`
}

type itemsGetByNameRequest struct {
	ItemName string `json:"item_name"`
}

// ========== postgres: languages ==========

type languagesRegisterRequest struct {
	LanguageCode string `json:"language_code"`
	Translation  any    `json:"translation"`
}

type languagesSimpleRegisterRequest struct {
	LanguageCode string `json:"language_code"`
}

type languageIDRequest struct {
	LanguageID int32 `json:"language_id"`
}

type languagesUpdateTranslationRequest struct {
	LanguageID  int32 `json:"language_id"`
	Translation any   `json:"translation"`
}

// ========== postgres: notify_subscriptions ==========

type notifySubscriptionsRegisterRequest struct {
	ServiceID        int32            `json:"service_id"`
	ExternalUserID   int64            `json:"external_user_id"`
	GameID           int32            `json:"game_id"`
	ExternalItemID   int64            `json:"external_item_id"`
	TrackingTargetID int32            `json:"tracking_target_id"`
	PreferredPrice   *decimal.Decimal `json:"preferred_price"`
}

type notifySubscriptionsDeleteRequest struct {
	ServiceID      int32 `json:"service_id"`
	ExternalUserID int64 `json:"external_user_id"`
	GameID         int32 `json:"game_id"`
	ExternalItemID int64 `json:"external_item_id"`
}

// ========== postgres: roles / services ==========

type rolesRegisterRequest struct {
	RoleName          string `json:"role_name"`
	RoleCanManageBans bool   `json:"role_can_manage_bans"`
}

type roleIDRequest struct {
	RoleID int32 `json:"role_id"`
}

type servicesRegisterRequest struct {
	ServiceName string `json:"service_name"`
}

type serviceIDRequest struct {
	ServiceID int32 `json:"service_id"`
}

// ========== postgres: system_data ==========

type systemDataWriteRequest struct {
	SystemDataKey   string `json:"system_data_key"`
	SystemDataValue any    `json:"system_data_value"`
}

type systemDataKeyRequest struct {
	SystemDataKey string `json:"system_data_key"`
}

// ========== postgres: tariffs ==========

type tariffsRegisterRequest struct {
	TariffName                        string `json:"tariff_name"`
	TariffTrackingItemsLimit          int32  `json:"tariff_tracking_items_limit"`
	TariffIncludeUserCaching          bool   `json:"tariff_include_user_caching"`
	TariffIncludePriorityNotification bool   `json:"tariff_include_priority_notification"`
}

type tariffIDRequest struct {
	TariffID int32 `json:"tariff_id"`
}

type tariffsUpdateNameRequest struct {
	TariffID   int32  `json:"tariff_id"`
	TariffName string `json:"tariff_name"`
}

// ========== postgres: tracking_targets ==========

type trackingTargetIDRequest struct {
	TrackingTargetID int32 `json:"tracking_target_id"`
}

type trackingTargetsRegisterRequest struct {
	TrackingTargetName string `json:"tracking_target_name"`
}

type trackingTargetsUpdateNameRequest struct {
	TrackingTargetID   int32  `json:"tracking_target_id"`
	TrackingTargetName string `json:"tracking_target_name"`
}

// ========== clickhouse ==========

type auditEntryRequest struct {
	Timestamp time.Time `json:"timestamp"`
	Level     string    `json:"level"`
	Source    string    `json:"source"`
	Message   string    `json:"message"`
	Duration  *uint32   `json:"duration"`
}

type auditLogWriteRequest struct {
	Entries []auditEntryRequest `json:"entries"`
}

type snapshotRowRequest struct {
	Timestamp      time.Time       `json:"timestamp"`
	ItemID         int32           `json:"item_id"`
	PurchasePrice  decimal.Decimal `json:"purchase_price"`
	SalePrice      decimal.Decimal `json:"sale_price"`
	PurchasesCount uint32          `json:"purchases_count"`
	SalesCount     uint32          `json:"sales_count"`
}

type historicalDataWriteRequest struct {
	Rows          []snapshotRowRequest `json:"rows"`
	MissedUpdates uint16               `json:"missed_updates"`
}

// ========== redis ==========

type redisKeyRequest struct {
	Key string `json:"key"`
}

type redisValuesRequest struct {
	Key    string   `json:"key"`
	Values []string `json:"values"`
}

type redisMemberRequest struct {
	Key    string `json:"key"`
	Member string `json:"member"`
}

type redisDictRequest struct {
	Key    string            `json:"key"`
	Fields map[string]string `json:"fields"`
}

type redisFieldRequest struct {
	Key   string `json:"key"`
	Field string `json:"field"`
}

type redisDictFieldSetRequest struct {
	Key   string `json:"key"`
	Field string `json:"field"`
	Value string `json:"value"`
}

type redisStringValueRequest struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type redisJSONRequest struct {
	Key        string `json:"key"`
	Value      any    `json:"value"`
	TTLSeconds int64  `json:"ttl_seconds"`
}

type redisJSONFieldRequest struct {
	Key   string `json:"key"`
	Field string `json:"field"`
	Value any    `json:"value"`
}

type redisCounterRequest struct {
	Key   string `json:"key"`
	Value int64  `json:"value"`
}

type redisExpireRequest struct {
	Key        string `json:"key"`
	TTLSeconds int64  `json:"ttl_seconds"`
}

type redisKeysRequest struct {
	Pattern string `json:"pattern"`
}

// ========== kafka ==========

type kafkaSendRequest struct {
	Topic   string `json:"topic"`
	Message string `json:"message"`
}

type kafkaGetUnreadRequest struct {
	Topic string `json:"topic"`
	Group string `json:"group"`
}
