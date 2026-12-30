// Package auditlog — разбор сообщений топика audit-log и их сгрузка
// в таблицу audit_log ClickHouse.
package auditlog

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	kafkago "github.com/segmentio/kafka-go"

	shclickhouse "project/shared/clickhouse"
)

// Entry — JSON-контракт сообщения топика audit-log:
//
//	{"timestamp": "2026-12-29T22:06:57.922+03:00", "level": "info",
//	 "source": "api-gateway", "message": "...", "duration": 42}
//
// timestamp — RFC3339 (допускаются дробные секунды: колонка DateTime64(6));
// level/source/message — обязательные непустые строки; duration — необязательное
// неотрицательное целое, отсутствие (или null) означает «длительность не
// измерялась» (NULL в таблице), 0 — «измерялась и равна нулю».
// Неизвестные поля игнорируются — контракта сообщения только растёт.
type Entry struct {
	Timestamp string  `json:"timestamp"`
	Level     string  `json:"level"`
	Source    string  `json:"source"`
	Message   string  `json:"message"`
	Duration  *uint32 `json:"duration"`
}

type Consumer struct {
	ch *shclickhouse.Client
}

func NewConsumer(ch *shclickhouse.Client) *Consumer {
	return &Consumer{ch: ch}
}

// Handle разбирает одно сообщение топика и пишет запись в audit_log.
//
// Невалидный JSON или пустые поля логируются и пропускаются (возврат nil —
// офсет коммитится): «ядовитое» сообщение не должно блокировать весь топик.
// Ошибка ClickHouse возвращается — офсет не коммитится, и сообщение будет
// перечитано после перезапуска цикла.
func (c *Consumer) Handle(ctx context.Context, msg kafkago.Message) error {
	entry, err := ParseEntry(msg.Value)
	if err != nil {
		log.Printf("audit-log: skipping message (topic=%s partition=%d offset=%d): %v; body: %q",
			msg.Topic, msg.Partition, msg.Offset, err, truncate(string(msg.Value), 200))
		return nil
	}
	if err := c.ch.WriteAuditLog(ctx, []shclickhouse.AuditEntry{entry}); err != nil {
		return fmt.Errorf("clickhouse write audit entry: %w", err)
	}
	return nil
}

// ParseEntry валидирует JSON сообщения и превращает его в AuditEntry
// для записи в ClickHouse.
func ParseEntry(value []byte) (shclickhouse.AuditEntry, error) {
	var e Entry
	if err := json.Unmarshal(value, &e); err != nil {
		return shclickhouse.AuditEntry{}, fmt.Errorf("invalid json: %w", err)
	}
	if e.Timestamp == "" {
		return shclickhouse.AuditEntry{}, fmt.Errorf("field timestamp is required")
	}
	ts, err := time.Parse(time.RFC3339, e.Timestamp)
	if err != nil {
		return shclickhouse.AuditEntry{}, fmt.Errorf("field timestamp: invalid RFC3339: %q", e.Timestamp)
	}
	if e.Level == "" {
		return shclickhouse.AuditEntry{}, fmt.Errorf("field level is required")
	}
	if e.Source == "" {
		return shclickhouse.AuditEntry{}, fmt.Errorf("field source is required")
	}
	if e.Message == "" {
		return shclickhouse.AuditEntry{}, fmt.Errorf("field message is required")
	}
	return shclickhouse.AuditEntry{
		Timestamp: ts,
		Level:     e.Level,
		Source:    e.Source,
		Message:   e.Message,
		Duration:  e.Duration,
	}, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
