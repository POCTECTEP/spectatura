// Package registration — разбор сообщений топика user-registration
// и регистрация пользователей в PostgreSQL.
package registration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5/pgconn"
	kafkago "github.com/segmentio/kafka-go"

	shpostgres "project/shared/postgres"
)

// Message — JSON-контракт сообщения топика user-registration:
//
//	{"service_id": 1, "external_user_id": 123456789,
//	 "username": "artyom", "truth_language": "ru"}
//
// username обязателен, но может быть null (у пользователя Telegram нет
// имени) — тогда в users.username пишется NULL. truth_language — сырой код
// языка из Telegram, пишется как есть. language_id в контракте нет: его
// выставляет БД (DEFAULT колонки users.language_id — 1/en). Неизвестные
// поля игнорируются — контракта сообщения только растёт.
type Message struct {
	ServiceID      int32   `json:"service_id"`
	ExternalUserID int64   `json:"external_user_id"`
	Username       *string `json:"username"`
	TruthLanguage  string  `json:"truth_language"`
}

type Consumer struct {
	pg *shpostgres.Client
}

func NewConsumer(pg *shpostgres.Client) *Consumer {
	return &Consumer{pg: pg}
}

// Handle разбирает одно сообщение топика и регистрирует пользователя.
//
// Невалидный JSON, отсутствующие поля и перманентные ошибки PostgreSQL
// (классы 22 и 23 — данные и ограничения, например несуществующий
// service_id) логируются и пропускаются (возврат nil — офсет коммитится):
// «ядовитое» сообщение не должно блокировать весь топик. Транзитные ошибки
// (PostgreSQL недоступен, таймаут) возвращаются — офсет не коммитится, и
// сообщение будет перечитано после перезапуска цикла; users_register
// идемпотентна, повтор безопасен.
func (c *Consumer) Handle(ctx context.Context, msg kafkago.Message) error {
	m, err := ParseMessage(msg.Value)
	if err != nil {
		log.Printf("user-registration: skipping message (topic=%s partition=%d offset=%d): %v; body: %q",
			msg.Topic, msg.Partition, msg.Offset, err, truncate(string(msg.Value), 200))
		return nil
	}
	if err := c.pg.UsersRegister(ctx, m.ServiceID, m.ExternalUserID, m.Username, nil, m.TruthLanguage); err != nil {
		if isPermanentPGError(err) {
			log.Printf("user-registration: skipping message (topic=%s partition=%d offset=%d): permanent: %v; body: %q",
				msg.Topic, msg.Partition, msg.Offset, err, truncate(string(msg.Value), 200))
			return nil
		}
		return fmt.Errorf("postgres register user: %w", err)
	}
	return nil
}

// ParseMessage валидирует JSON сообщения и превращает его в Message
// для регистрации.
func ParseMessage(value []byte) (Message, error) {
	var w wireMessage
	if err := json.Unmarshal(value, &w); err != nil {
		return Message{}, fmt.Errorf("invalid json: %w", err)
	}
	if w.ServiceID <= 0 {
		return Message{}, fmt.Errorf("field service_id must be a positive integer")
	}
	if w.ExternalUserID <= 0 {
		return Message{}, fmt.Errorf("field external_user_id must be a positive integer")
	}
	if len(w.Username) == 0 {
		return Message{}, fmt.Errorf("field username is required")
	}
	var username *string
	if err := json.Unmarshal(w.Username, &username); err != nil {
		return Message{}, fmt.Errorf("field username: expected string or null: %w", err)
	}
	if w.TruthLanguage == "" {
		return Message{}, fmt.Errorf("field truth_language is required")
	}
	return Message{
		ServiceID:      w.ServiceID,
		ExternalUserID: w.ExternalUserID,
		Username:       username,
		TruthLanguage:  w.TruthLanguage,
	}, nil
}

// wireMessage — сырой облик JSON-сообщения: username держится как
// RawMessage, чтобы отличить отсутствие поля от явного null.
type wireMessage struct {
	ServiceID      int32           `json:"service_id"`
	ExternalUserID int64           `json:"external_user_id"`
	Username       json.RawMessage `json:"username"`
	TruthLanguage  string          `json:"truth_language"`
}

// isPermanentPGError отличает перманентную ошибку PostgreSQL — ту, что не
// исчезнет от повтора (классы 22 «data exception» и 23 «integrity
// constraint violation», например несуществующий service_id) — от
// транзитной, которую есть смысл повторить.
func isPermanentPGError(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return len(pgErr.Code) >= 2 && (pgErr.Code[:2] == "22" || pgErr.Code[:2] == "23")
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
