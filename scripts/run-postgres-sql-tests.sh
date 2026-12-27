#!/bin/sh
# Тесты SQL-функций из containers/init/postgres/03-init.sql.
#
# Поднимает ОДНОРАЗОВЫЙ postgres-контейнер (образ postgres:16-alpine, как в
# docker-compose) и монтирует containers/init/postgres в /docker-entrypoint-initdb.d:
# entrypoint сам применит 01 -> 02 -> 03. Затем внутри контейнера выполняется
# tests/postgres/03_functions_test.sql. Базы данных на хосте НЕ затрагиваются;
# контейнер удаляется при выходе (включая падение и Ctrl-C).
#
# Предусловия:
#   - docker с запущенным демоном (образ скачается при первом запуске)
#
# Запуск:
#   scripts/run-postgres-sql-tests.sh
#
# Переопределения окружения:
#   PG_IMAGE — образ postgres (по умолчанию postgres:16-alpine)
set -eu

cd "$(dirname "$0")/.."

PG_IMAGE="${PG_IMAGE:-postgres:16-alpine}"
PG_TEST_USER="sqltest"
PG_TEST_DB="sqltest"
CONTAINER="spectatura-sql-tests-$$"
TEST_FILE="tests/postgres/03_functions_test.sql"

command -v docker >/dev/null 2>&1 || { echo "docker не найден в PATH" >&2; exit 1; }
docker info >/dev/null 2>&1 || { echo "docker daemon не запущен" >&2; exit 1; }
[ -f "$TEST_FILE" ] || { echo "файл тестов не найден: $TEST_FILE" >&2; exit 1; }

cleanup() { docker rm -f "$CONTAINER" >/dev/null 2>&1 || true; }
trap cleanup EXIT
trap 'cleanup; exit 130' INT
trap 'cleanup; exit 143' TERM

echo "==> Поднимаю одноразовый postgres ($PG_IMAGE)..."
docker run -d \
    --name "$CONTAINER" \
    -e POSTGRES_USER="$PG_TEST_USER" \
    -e POSTGRES_PASSWORD="$PG_TEST_USER" \
    -e POSTGRES_DB="$PG_TEST_DB" \
    -v "$PWD/containers/init/postgres:/docker-entrypoint-initdb.d:ro" \
    "$PG_IMAGE" >/dev/null

echo "==> Жду готовности postgres (применяются init 01 -> 02 -> 03)..."
# Проба по TCP (127.0.0.1): временный сервер entrypoint'а во время прогона
# init-файлов TCP не слушает, поэтому проба не может сработать раньше времени;
# реальный сервер стартует уже с применённой схемой и созданной БД.
i=0
until docker exec "$CONTAINER" pg_isready -h 127.0.0.1 -U "$PG_TEST_USER" >/dev/null 2>&1; do
    status="$(docker inspect -f '{{.State.Status}}' "$CONTAINER" 2>/dev/null || echo missing)"
    case "$status" in
        exited|dead|missing)
            echo "postgres-контейнер завершился во время инициализации:" >&2
            docker logs "$CONTAINER" >&2 || true
            exit 1
            ;;
    esac
    i=$((i + 1))
    if [ "$i" -ge 120 ]; then
        echo "postgres не готов за 120 секунд" >&2
        docker logs "$CONTAINER" >&2 || true
        exit 1
    fi
    sleep 1
done

echo "==> Запускаю тесты..."
docker cp "$TEST_FILE" "$CONTAINER:/tmp/03_functions_test.sql" >/dev/null

set +e
OUT="$(docker exec "$CONTAINER" psql -v ON_ERROR_STOP=1 -U "$PG_TEST_USER" -d "$PG_TEST_DB" -f /tmp/03_functions_test.sql 2>&1)"
RC=$?
set -e

printf '%s\n' "$OUT"

PASS_COUNT="$(printf '%s\n' "$OUT" | grep -c 'PASS' || true)"
FAIL_COUNT="$(printf '%s\n' "$OUT" | grep -c 'FAIL' || true)"
echo ""
echo "==> PASS: $PASS_COUNT, FAIL: $FAIL_COUNT"

if [ "$RC" -ne 0 ]; then
    echo "==> Тесты упали (код возврата psql: $RC)" >&2
    exit 1
fi
if [ "$FAIL_COUNT" -ne 0 ]; then
    echo "==> Тесты упали" >&2
    exit 1
fi
case "$OUT" in
    *"ALL TESTS PASSED"*) echo "==> ALL TESTS PASSED" ;;
    *) echo "==> не найден финальный маркер ALL TESTS PASSED" >&2; exit 1 ;;
esac