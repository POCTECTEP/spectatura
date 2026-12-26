// Package integration содержит интеграционные тесты клиентов shared/ против ЖИВЫХ
// сервисов (PostgreSQL, ClickHouse, Redis, Kafka, загрузчик .env).
//
// Тесты управляются переменными окружения; если переменная не задана — соответствующий
// тест пропускается (SKIP), поэтому голый `go test ./...` проходит без сервисов.
// Готовый запускчик с подстановкой значений из .env: scripts/run-shared-tests.sh.
//
// ВНИМАНИЕ: тесты ClickHouse TRUNCATE'ят historical_data, data_for_neuralnet и audit_log
// в базе из TEST_CLICKHOUSE_DB — указывайте черновую базу, а не базу с важными данными.
package integration

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	shclickhouse "project/shared/clickhouse"
	shenv "project/shared/env"
	shpostgres "project/shared/postgres"
	shredis "project/shared/redis"

	"github.com/shopspring/decimal"
)

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// envOrSkip возвращает значение переменной окружения; если пуста — пропускает тест.
func envOrSkip(t *testing.T, name string) string {
	t.Helper()
	v := os.Getenv(name)
	if v == "" {
		t.Skipf("%s не задана — тест пропущен (см. scripts/run-shared-tests.sh)", name)
	}
	return v
}

func TestPostgresClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	dsn := envOrSkip(t, "TEST_POSTGRES_DSN")
	c, err := shpostgres.NewClient(ctx, dsn, 5)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	if _, err := c.Exec(ctx, `DROP TABLE IF EXISTS zz_integration_pg`); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if _, err := c.Exec(ctx, `CREATE TABLE zz_integration_pg (
		id serial PRIMARY KEY,
		name text NOT NULL,
		amount numeric,
		active boolean NOT NULL DEFAULT true
	)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer ccancel()
		_, _ = c.Exec(cctx, `DROP TABLE IF EXISTS zz_integration_pg`)
	})

	affected, err := c.Exec(ctx, `INSERT INTO zz_integration_pg (name, amount) VALUES ($1, $2), ($3, $4)`,
		"item-1", 12.34, "item-2", nil)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if affected != 2 {
		t.Errorf("Exec affected = %d, want 2", affected)
	}

	rows, err := c.Query(ctx, `SELECT id, name, amount, active FROM zz_integration_pg ORDER BY id`)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	r0 := rows[0]
	if r0["name"] != "item-1" {
		t.Errorf("name = %v (%T), want item-1", r0["name"], r0["name"])
	}
	if r0["active"] != true {
		t.Errorf("active = %v (%T), want true", r0["active"], r0["active"])
	}
	t.Logf("  row0: id=%v(%T) amount=%v(%T)", r0["id"], r0["id"], r0["amount"], r0["amount"])

	// WHERE с параметром + NULL
	rows, err = c.Query(ctx, `SELECT amount FROM zz_integration_pg WHERE name = $1`, "item-2")
	if err != nil || len(rows) != 1 {
		t.Fatalf("where query: %v rows=%d", err, len(rows))
	}
	if rows[0]["amount"] != nil {
		t.Errorf("NULL amount = %v (%T), want nil", rows[0]["amount"], rows[0]["amount"])
	}

	// Пустая выборка
	rows, err = c.Query(ctx, `SELECT id FROM zz_integration_pg WHERE id = $1`, -1)
	if err != nil || len(rows) != 0 {
		t.Errorf("empty select: %v rows=%d, want 0 nil", err, len(rows))
	}

	// Невалидный SQL -> ошибка
	if _, err := c.Query(ctx, `SELECT * FROM zz_no_such_table`); err == nil {
		t.Errorf("bad SQL: want error, got nil")
	} else {
		t.Logf("PASS bad SQL errors: %v", firstLine(err.Error()))
	}

	c.Close() // у postgres-клиента Close() без возврата
	// Close на втором клиенте — семантика «pool closed» (не мешает cleanup основного)
	c2, err := shpostgres.NewClient(ctx, dsn, 1)
	if err != nil {
		t.Fatalf("NewClient(2): %v", err)
	}
	c2.Close()
	if _, err := c2.Query(ctx, `SELECT 1`); err == nil {
		t.Errorf("query after Close: want error, got nil")
	} else {
		t.Logf("PASS postgres: post-Close query errors: %v", firstLine(err.Error()))
	}
	t.Logf("PASS postgres: connect/Exec/Query/$-params/NULL/empty/bad-SQL/Close all good")
}

func TestClickHouseClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	addr := envOrSkip(t, "TEST_CLICKHOUSE_ADDR")
	db := envOrSkip(t, "TEST_CLICKHOUSE_DB")
	user := os.Getenv("TEST_CLICKHOUSE_USER")
	if user == "" {
		user = "default"
	}
	pass := os.Getenv("TEST_CLICKHOUSE_PASSWORD")

	t.Logf("NOTE: будут TRUNCATE'нуты historical_data, data_for_neuralnet, audit_log в базе %q", db)

	c, err := shclickhouse.NewClient(ctx, addr, db, user, pass)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Logf("PASS NewClient: connected to db=%s via native %s", db, addr)

	for _, tbl := range []string{"historical_data", "data_for_neuralnet", "audit_log"} {
		if err := c.Exec(ctx, fmt.Sprintf("TRUNCATE TABLE IF EXISTS %s.%s", db, tbl)); err != nil {
			t.Fatalf("truncate %s: %v", tbl, err)
		}
	}

	ts := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

	// Exec с ?-параметрами (путь Exec принимает float64 для Decimal-колонок)
	if err := c.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.historical_data
		(timestamp, item_id, purchase_price, sale_price, purchases_count, sales_count, missed_updates)
		VALUES (?,?,?,?,?,?,?)`, db),
		ts, int32(42), 123.45, 200.50, uint32(7), uint32(3), uint16(1)); err != nil {
		t.Fatalf("Exec insert: %v", err)
	}
	t.Logf("PASS Exec(INSERT): ?-params incl. float64 for Decimal accepted")

	rows, err := c.Query(ctx, fmt.Sprintf(`SELECT timestamp, item_id, purchase_price, sale_price,
		purchases_count, sales_count, missed_updates FROM %s.historical_data WHERE item_id = ?`, db), int32(42))
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	r := rows[0]
	if v, ok := r["item_id"].(int32); !ok || v != 42 {
		t.Errorf("item_id = %v (%T), want int32(42)", r["item_id"], r["item_id"])
	}
	if d, ok := r["purchase_price"].(decimal.Decimal); !ok || d.Cmp(decimal.RequireFromString("123.45")) != 0 {
		t.Errorf("purchase_price = %v (%T), want decimal 123.45", r["purchase_price"], r["purchase_price"])
	}
	if tm, ok := r["timestamp"].(time.Time); !ok || !tm.Equal(ts) {
		t.Errorf("timestamp = %v (%T), want %v", r["timestamp"], r["timestamp"], ts)
	}
	t.Logf("  row0: item_id=%v purchase=%v(%T) ts=%v(%T)", r["item_id"], r["purchase_price"], r["purchase_price"], r["timestamp"], r["timestamp"])
	t.Logf("PASS Query(historical_data): нативные типы декодированы (старый баг *any ушёл)")

	// Пустая выборка с ?-параметром
	rows, err = c.Query(ctx, fmt.Sprintf(`SELECT item_id FROM %s.historical_data WHERE item_id = ?`, db), int32(999))
	if err != nil || len(rows) != 0 {
		t.Errorf("empty select: %v rows=%d, want 0 nil", err, len(rows))
	}
	t.Logf("PASS Query(WHERE ?-param + empty result)")

	// audit_log: Nullable(UInt32) -> uint32/nil, LowCardinality -> string, DateTime64 -> time.Time
	ts64 := time.Date(2026, 12, 26, 10, 5, 0, 123000000, time.UTC)
	if err := c.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.audit_log (timestamp, level, source, message, duration) VALUES (?,?,?,?,?)`, db),
		ts64, "INFO", "integration-test", "with duration", uint32(123)); err != nil {
		t.Fatalf("audit insert 1: %v", err)
	}
	if err := c.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.audit_log (timestamp, level, source, message, duration) VALUES (?,?,?,?,?)`, db),
		ts64, "ERROR", "integration-test", "null duration", nil); err != nil {
		t.Fatalf("audit insert 2 (nil for Nullable): %v", err)
	}
	rows, err = c.Query(ctx, fmt.Sprintf(`SELECT timestamp, level, source, message, duration FROM %s.audit_log ORDER BY message`, db))
	if err != nil {
		t.Fatalf("audit query: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("audit rows = %d, want 2", len(rows))
	}
	if rows[0]["duration"] != nil {
		t.Errorf("NULL duration = %v (%T), want nil", rows[0]["duration"], rows[0]["duration"])
	}
	if v, ok := rows[1]["duration"].(uint32); !ok || v != 123 {
		t.Errorf("duration = %v (%T), want uint32(123)", rows[1]["duration"], rows[1]["duration"])
	}
	if rows[0]["level"] != "ERROR" || rows[1]["level"] != "INFO" {
		t.Errorf("level = %v/%v, want ERROR/INFO (LowCardinality -> string)", rows[0]["level"], rows[1]["level"])
	}
	if _, ok := rows[0]["timestamp"].(time.Time); !ok {
		t.Errorf("audit timestamp = %T, want time.Time", rows[0]["timestamp"])
	}
	t.Logf("PASS Query(audit_log): Nullable UInt32 -> uint32(123)/nil, LowCardinality -> string, DateTime64 -> time.Time")

	// data_for_neuralnet: полная схема (27 колонок, все семейства типов)
	if err := c.Exec(ctx, fmt.Sprintf(`INSERT INTO %s.data_for_neuralnet
		(timestamp, item_id, hour_sin, hour_cos, day_sin, day_cos, is_weekend, month_of_year,
		 missed_updates, is_data_stale, data_freshness_score,
		 log_return_1h, log_return_6h, log_return_24h, log_return_7d,
		 trend_slope_24h, volatility_24h, volatility_7d, percentile_rank_7d, percentile_rank_30d,
		 distance_to_hist_max, distance_to_hist_min, is_near_floor,
		 spread_vs_commission, relative_bid_strength, liquidity_depth_log, target)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, db),
		ts, int32(42), 0.5, 0.5, 0.1, 0.9, uint8(1), uint8(12),
		uint16(0), uint8(0), float32(0.75),
		0.01, 0.02, 0.03, 0.04,
		0.05, 0.06, 0.07, 0.08, 0.09,
		10.00, 5.00, uint8(0),
		0.15, 0.85, 1.2, int8(1)); err != nil {
		t.Fatalf("neuralnet insert: %v", err)
	}
	rows, err = c.Query(ctx, fmt.Sprintf(`SELECT hour_sin, data_freshness_score, is_weekend, month_of_year,
		missed_updates, distance_to_hist_max, target FROM %s.data_for_neuralnet WHERE item_id = ?`, db), int32(42))
	if err != nil {
		t.Fatalf("neuralnet query: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("neuralnet rows = %d, want 1", len(rows))
	}
	r = rows[0]
	if v, ok := r["hour_sin"].(float64); !ok || v != 0.5 {
		t.Errorf("hour_sin = %v (%T), want float64(0.5)", r["hour_sin"], r["hour_sin"])
	}
	if v, ok := r["data_freshness_score"].(float32); !ok || v != 0.75 {
		t.Errorf("data_freshness_score = %v (%T), want float32(0.75)", r["data_freshness_score"], r["data_freshness_score"])
	}
	if v, ok := r["is_weekend"].(uint8); !ok || v != 1 {
		t.Errorf("is_weekend = %v (%T), want uint8(1)", r["is_weekend"], r["is_weekend"])
	}
	if v, ok := r["month_of_year"].(uint8); !ok || v != 12 {
		t.Errorf("month_of_year = %v (%T), want uint8(12)", r["month_of_year"], r["month_of_year"])
	}
	if v, ok := r["missed_updates"].(uint16); !ok || v != 0 {
		t.Errorf("missed_updates = %v (%T), want uint16(0)", r["missed_updates"], r["missed_updates"])
	}
	if d, ok := r["distance_to_hist_max"].(decimal.Decimal); !ok || d.Cmp(decimal.RequireFromString("10")) != 0 {
		t.Errorf("distance_to_hist_max = %v (%T), want decimal 10", r["distance_to_hist_max"], r["distance_to_hist_max"])
	}
	if v, ok := r["target"].(int8); !ok || v != 1 {
		t.Errorf("target = %v (%T), want int8(1)", r["target"], r["target"])
	}
	t.Logf("PASS Query(data_for_neuralnet): Int32/Float64/Float32/UInt8/UInt16/Int8/Decimal декодированы нативно")

	// NewBatch: Append принимает по аргументу на колонку; для Decimal — только decimal.Decimal
	if err := c.Exec(ctx, fmt.Sprintf("TRUNCATE TABLE %s.historical_data", db)); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	batch, err := c.NewBatch(ctx, fmt.Sprintf(`INSERT INTO %s.historical_data
		(timestamp, item_id, purchase_price, sale_price, purchases_count, sales_count, missed_updates)
		VALUES (?,?,?,?,?,?,?)`, db))
	if err != nil {
		t.Fatalf("NewBatch: %v", err)
	}
	if err := batch.Append(ts, int32(1), decimal.RequireFromString("1.11"), decimal.RequireFromString("2.22"), uint32(1), uint32(0), uint16(0)); err != nil {
		t.Fatalf("batch.Append: %v", err)
	}
	if err := batch.Append(ts.Add(time.Minute), int32(2), decimal.RequireFromString("3.33"), decimal.RequireFromString("4.44"), uint32(2), uint32(0), uint16(0)); err != nil {
		t.Fatalf("batch.Append: %v", err)
	}
	if err := batch.Send(); err != nil {
		t.Fatalf("batch.Send: %v", err)
	}
	brows, err := c.Query(ctx, fmt.Sprintf("SELECT count() AS c FROM %s.historical_data", db))
	if err != nil {
		t.Fatalf("count query: %v", err)
	}
	if v, ok := brows[0]["c"].(uint64); !ok || v != 2 {
		t.Errorf("count after batch = %v (%T), want uint64(2)", brows[0]["c"], brows[0]["c"])
	}
	t.Logf("PASS NewBatch: 2 строки добавлены+отправлены (decimal.Decimal), count=%v", brows[0]["c"])
	t.Logf("NOTE: batch.Append требует decimal.Decimal для Decimal-колонок (float64 — ошибка), а Exec с ?-параметрами float64 принимает")

	// Невалидный SQL -> ошибка
	if _, err := c.Query(ctx, fmt.Sprintf("SELECT * FROM %s.no_such_table", db)); err == nil {
		t.Errorf("bad SQL: want error, got nil")
	} else {
		t.Logf("PASS bad SQL errors: %v", firstLine(err.Error()))
	}

	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := c.Query(ctx, "SELECT 1"); err == nil {
		t.Errorf("query after Close: want error, got nil")
	} else {
		t.Logf("PASS Close: post-Close query errors: %v", firstLine(err.Error()))
	}
}

func TestRedisClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	addr := envOrSkip(t, "TEST_REDIS_ADDR")
	pass := os.Getenv("TEST_REDIS_PASSWORD")

	c, err := shredis.NewClient(ctx, addr, pass)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	const key = "zz:integration:demo"
	if _, err := c.Query(ctx, "SET", key, "42"); err != nil {
		t.Fatalf("SET: %v", err)
	}
	v, err := c.Query(ctx, "GET", key)
	if err != nil || v != "42" {
		t.Errorf("GET = %v (%T) err=%v, want 42", v, v, err)
	}
	v, err = c.Query(ctx, "INCR", key)
	if err != nil {
		t.Fatalf("INCR: %v", err)
	}
	t.Logf("  INCR -> %v (%T)", v, v)

	// Отсутствующий ключ: redis.Nil маппится в (nil, nil)
	v, err = c.Query(ctx, "GET", key+":definitely-missing")
	if err != nil || v != nil {
		t.Errorf("missing key = %v err=%v, want nil nil", v, err)
	}

	if _, err := c.Query(ctx, "DEL", key); err != nil {
		t.Fatalf("DEL: %v", err)
	}

	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := c.Query(ctx, "PING"); err == nil {
		t.Errorf("query after Close: want error, got nil")
	} else {
		t.Logf("PASS Close: post-Close query errors: %v", firstLine(err.Error()))
	}
	t.Logf("PASS redis: SET/GET/INCR/DEL/Nil-mapping/Close all good")
}

func TestEnvLoader(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, ".env"),
		[]byte("ZZ_ITEST_FOUND=from-file\nZZ_ITEST_PRECEDENCE=file-value\n"), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}
	sub := filepath.Join(tmp, "services", "telegram-gateway")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Chdir(sub)

	os.Unsetenv("ZZ_ITEST_FOUND")
	t.Setenv("ZZ_ITEST_PRECEDENCE", "system-value")

	shenv.Load()

	if got := os.Getenv("ZZ_ITEST_FOUND"); got != "from-file" {
		t.Errorf("walk-up: ZZ_ITEST_FOUND = %q, want from-file (.env в родителе)", got)
	}
	if got := os.Getenv("ZZ_ITEST_PRECEDENCE"); got != "system-value" {
		t.Errorf("precedence: ZZ_ITEST_PRECEDENCE = %q, want system-value (godotenv не перезаписывает)", got)
	}
	t.Logf("PASS env: walk-up находит .env в родителе, системные переменные имеют приоритет")
}