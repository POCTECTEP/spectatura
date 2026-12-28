// Package store — запись снимков рынка в ClickHouse.
package store

import (
	"context"
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	"project/shared/clickhouse"
)

// SnapshotRow — снимок рынка по одному предмету.
type SnapshotRow struct {
	Timestamp      time.Time
	ItemID         int32
	PurchasePrice  decimal.Decimal
	SalePrice      decimal.Decimal
	PurchasesCount uint32
	SalesCount     uint32
}

const insertQuery = `INSERT INTO historical_data
	(timestamp, item_id, purchase_price, sale_price, purchases_count, sales_count, missed_updates)
	VALUES (?,?,?,?,?,?,?)`

// WriteSnapshot записывает пачку снимков рынка в historical_data одним INSERT;
// missedUpdates общий для всей пачки и проставляется каждой строке.
func WriteSnapshot(ctx context.Context, c *clickhouse.Client, rows []SnapshotRow, missedUpdates uint16) error {
	if len(rows) == 0 {
		return nil
	}

	batch, err := c.NewBatch(ctx, insertQuery)
	if err != nil {
		return fmt.Errorf("store: подготовить батч historical_data: %w", err)
	}

	for _, r := range rows {
		if err := batch.Append(r.Timestamp, r.ItemID, r.PurchasePrice, r.SalePrice,
			r.PurchasesCount, r.SalesCount, missedUpdates); err != nil {
			return fmt.Errorf("store: добавить строку historical_data: %w", err)
		}
	}

	if err := batch.Send(); err != nil {
		return fmt.Errorf("store: отправить батч historical_data: %w", err)
	}
	return nil
}
