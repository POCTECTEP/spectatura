#!/bin/sh
# Интеграционные тесты клиентов shared/ против ЖИВЫХ сервисов.
#
# Предусловия:
#   - Go 1.27+ в PATH
#   - живые сервисы: docker compose up -d postgres clickhouse redis kafka garage
#     (или любые локальные инстансы — адреса/учётки перекрываются переменными TEST_*)
#   - .env в корне репозитория (порты и учётки compose) — читается автоматически
#
# ВНИМАНИЕ: тесты ClickHouse TRUNCATE'ят historical_data, data_for_neuralnet и
# audit_log в базе из CLICKHOUSE_NAME (.env). Не указывайте базу с важными данными.
#
# Запуск:
#   scripts/run-shared-tests.sh                # все тесты, значения из .env
#   scripts/run-shared-tests.sh -run TestKafka # аргументы проксируются в go test
#
# Переопределения окружения:
#   TEST_POSTGRES_DSN, TEST_CLICKHOUSE_ADDR, TEST_CLICKHOUSE_DB,
#   TEST_CLICKHOUSE_USER, TEST_CLICKHOUSE_PASSWORD, TEST_REDIS_ADDR,
#   TEST_REDIS_PASSWORD, TEST_KAFKA_BROKERS,
#   TEST_GARAGE_ENDPOINT, TEST_GARAGE_REGION, TEST_GARAGE_ACCESS_KEY, TEST_GARAGE_SECRET_KEY
set -eu

cd "$(dirname "$0")/.."

if [ -f .env ]; then
    set -a
    . ./.env
    set +a
fi

command -v go >/dev/null 2>&1 || { echo "go не найден в PATH" >&2; exit 1; }

# Значения по умолчанию из .env (порты/учётки compose). Промежуточные переменные —
# ради совместимости с POSIX sh (dash не переваривает вложенные ${VAR:-${OTHER}}).
PG_USER="${POSTGRES_USER:-postgres}"
PG_PASS="${POSTGRES_PASSWORD:-}"
PG_PORT="${POSTGRES_PORT:-5432}"
PG_NAME="${POSTGRES_NAME:-postgres}"
PG_DSN_DEF="postgres://${PG_USER}:${PG_PASS}@localhost:${PG_PORT}/${PG_NAME}?sslmode=disable"
CH_ADDR_DEF="localhost:${CLICKHOUSE_PORT_1:-9000}"
CH_DB_DEF="${CLICKHOUSE_NAME:-}"
CH_USER_DEF="${CLICKHOUSE_USER:-default}"
CH_PASS_DEF="${CLICKHOUSE_PASSWORD:-}"
REDIS_DEF="localhost:${REDIS_PORT:-6379}"
KAFKA_DEF="${KAFKA_HOST:-localhost}:${KAFKA_PORT:-9092}"
GARAGE_ENDPOINT_DEF="http://localhost:${GARAGE_PORT:-3900}"
GARAGE_REGION_DEF="${GARAGE_S3_REGION:-garage}"

export TEST_POSTGRES_DSN="${TEST_POSTGRES_DSN:-$PG_DSN_DEF}"
export TEST_CLICKHOUSE_ADDR="${TEST_CLICKHOUSE_ADDR:-$CH_ADDR_DEF}"
export TEST_CLICKHOUSE_DB="${TEST_CLICKHOUSE_DB:-$CH_DB_DEF}"
export TEST_CLICKHOUSE_USER="${TEST_CLICKHOUSE_USER:-$CH_USER_DEF}"
export TEST_CLICKHOUSE_PASSWORD="${TEST_CLICKHOUSE_PASSWORD:-$CH_PASS_DEF}"
export TEST_REDIS_ADDR="${TEST_REDIS_ADDR:-$REDIS_DEF}"
export TEST_REDIS_PASSWORD="${TEST_REDIS_PASSWORD:-}"
export TEST_KAFKA_BROKERS="${TEST_KAFKA_BROKERS:-$KAFKA_DEF}"
export TEST_GARAGE_ENDPOINT="${TEST_GARAGE_ENDPOINT:-$GARAGE_ENDPOINT_DEF}"
export TEST_GARAGE_REGION="${TEST_GARAGE_REGION:-$GARAGE_REGION_DEF}"
export TEST_GARAGE_ACCESS_KEY="${TEST_GARAGE_ACCESS_KEY:-$GARAGE_DEFAULT_ACCESS_KEY}"
export TEST_GARAGE_SECRET_KEY="${TEST_GARAGE_SECRET_KEY:-$GARAGE_DEFAULT_SECRET_KEY}"

# TIPS: если TEST_CLICKHOUSE_DB пуста (нет CLICKHOUSE_NAME в .env) — тесты CH будут пропущены.
cd shared
GOWORK=off go test -v -timeout 300s ./integration/ "$@"