// Package store — запись audit-логов в ClickHouse.
package store

import (
	"context"
	"fmt"
	"time"

	"project/shared/clickhouse"
)

// Entry — одна запись аудита.
type Entry struct {
	Timestamp time.Time
	Level     string
	Source    string
	Message   string
	// Duration: nil — длительность не измерялась (NULL в таблице),
	// 0 — измерялась и равна нулю.
	Duration *uint32
}

const insertQuery = `INSERT INTO audit_log (timestamp, level, source, message, duration) VALUES (?,?,?,?,?)`

// WriteAuditLog записывает пачку логов в audit_log одним INSERT: батчи —
// рекомендуемый способ записи в ClickHouse (меньше частей, меньше слияний).
func WriteAuditLog(ctx context.Context, c *clickhouse.Client, entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}

	batch, err := c.NewBatch(ctx, insertQuery)
	if err != nil {
		return fmt.Errorf("store: подготовить батч audit_log: %w", err)
	}

	for _, e := range entries {
		var duration any
		if e.Duration != nil {
			duration = *e.Duration
		}
		if err := batch.Append(e.Timestamp, e.Level, e.Source, e.Message, duration); err != nil {
			return fmt.Errorf("store: добавить запись audit_log: %w", err)
		}
	}

	if err := batch.Send(); err != nil {
		return fmt.Errorf("store: отправить батч audit_log: %w", err)
	}
	return nil
}
