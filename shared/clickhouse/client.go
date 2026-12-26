package clickhouse

import (
	"context"
	"fmt"
	"reflect"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

type Client struct {
	Conn clickhouse.Conn
}

func NewClient(ctx context.Context, addr, db, user, pass string) (*Client, error) {
	conn, err := clickhouse.Open(&clickhouse.Options{
		Addr: []string{addr},
		Auth: clickhouse.Auth{
			Database: db,
			Username: user,
			Password: pass,
		},
		MaxOpenConns: 20,
		MaxIdleConns: 10,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to configure clickhouse connection: %w", err)
	}

	if err := conn.Ping(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping clickhouse: %w", err)
	}

	return &Client{Conn: conn}, nil
}

func (c *Client) Exec(ctx context.Context, sql string, params ...any) error {
	return c.Conn.Exec(ctx, sql, params...)
}

// Query выполняет запрос и возвращает строки в виде maps: имя колонки -> значение.
// Значения — нативные Go-типы, соответствующие типам колонок (driver.ColumnType.ScanType);
// NULL передаётся как nil. clickhouse-go v2 не поддерживает скан в *any,
// поэтому для каждой колонки выделяем конкретный destination через reflection по ScanType.
func (c *Client) Query(ctx context.Context, sql string, params ...any) ([]map[string]any, error) {
	rows, err := c.Conn.Query(ctx, sql, params...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols := rows.ColumnTypes()
	names := rows.Columns()

	var result []map[string]any
	for rows.Next() {
		holders := make([]reflect.Value, len(cols))
		dests := make([]any, len(cols))
		for i, col := range cols {
			scanType := col.ScanType()
			if scanType == nil {
				return nil, fmt.Errorf("clickhouse: unsupported column type for %q", names[i])
			}
			holders[i] = reflect.New(scanType)
			dests[i] = holders[i].Interface()
		}
		if err := rows.Scan(dests...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(cols))
		for i, col := range cols {
			v := holders[i].Elem()
			if col.Nullable() {
				// Nullable-колонки сканируются в *T: NULL -> nil, иначе раскрываем указатель.
				if v.IsNil() {
					row[names[i]] = nil
					continue
				}
				v = v.Elem()
			}
			row[names[i]] = v.Interface()
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (c *Client) NewBatch(ctx context.Context, query string) (driver.Batch, error) {
	return c.Conn.PrepareBatch(ctx, query)
}

// Close закрывает пул соединений клиента.
func (c *Client) Close() error {
	return c.Conn.Close()
}