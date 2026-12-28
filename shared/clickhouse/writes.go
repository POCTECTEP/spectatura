package clickhouse

import (
	"context"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

// AuditEntry — одна запись аудита для WriteAuditLog.
type AuditEntry struct {
	Timestamp time.Time
	Level     string
	Source    string
	Message   string
	// Duration: nil — длительность не измерялась (NULL в таблице),
	// 0 — измерялась и равна нулю.
	Duration *uint32
}

const auditLogInsert = `INSERT INTO audit_log (timestamp, level, source, message, duration) VALUES (?,?,?,?,?)`

// WriteAuditLog записывает пачку логов в audit_log одним INSERT: батчи —
// рекомендуемый способ записи в ClickHouse (меньше частей, меньше слияний).
func (c *Client) WriteAuditLog(ctx context.Context, entries []AuditEntry) error {
	if len(entries) == 0 {
		return nil
	}

	batch, err := c.NewBatch(ctx, auditLogInsert)
	if err != nil {
		return fmt.Errorf("clickhouse: подготовить батч audit_log: %w", err)
	}

	for _, e := range entries {
		var duration any
		if e.Duration != nil {
			duration = *e.Duration
		}
		if err := batch.Append(e.Timestamp, e.Level, e.Source, e.Message, duration); err != nil {
			return fmt.Errorf("clickhouse: добавить запись audit_log: %w", err)
		}
	}

	if err := batch.Send(); err != nil {
		return fmt.Errorf("clickhouse: отправить батч audit_log: %w", err)
	}
	return nil
}

// SnapshotRow — снимок рынка по одному предмету для WriteHistoricalData.
type SnapshotRow struct {
	Timestamp      time.Time
	ItemID         int32
	PurchasePrice  decimal.Decimal
	SalePrice      decimal.Decimal
	PurchasesCount uint32
	SalesCount     uint32
}

const historicalDataInsert = `INSERT INTO historical_data
	(timestamp, item_id, purchase_price, sale_price, purchases_count, sales_count, missed_updates)
	VALUES (?,?,?,?,?,?,?)`

// WriteHistoricalData записывает пачку снимков рынка в historical_data одним INSERT;
// missedUpdates общий для всей пачки и проставляется каждой строке.
func (c *Client) WriteHistoricalData(ctx context.Context, rows []SnapshotRow, missedUpdates uint16) error {
	if len(rows) == 0 {
		return nil
	}

	batch, err := c.NewBatch(ctx, historicalDataInsert)
	if err != nil {
		return fmt.Errorf("clickhouse: подготовить батч historical_data: %w", err)
	}

	for _, r := range rows {
		if err := batch.Append(r.Timestamp, r.ItemID, r.PurchasePrice, r.SalePrice,
			r.PurchasesCount, r.SalesCount, missedUpdates); err != nil {
			return fmt.Errorf("clickhouse: добавить строку historical_data: %w", err)
		}
	}

	if err := batch.Send(); err != nil {
		return fmt.Errorf("clickhouse: отправить батч historical_data: %w", err)
	}
	return nil
}
