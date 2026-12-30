// Package api — HTTP-обработчики api-gateway: ручки формата table/action,
// где каждая вызывает функцию shared-компонента (postgres, clickhouse, redis, kafka)
// с аргументами из тела запроса.
//
// Формат ответа: {"ok": true, "result": ...} либо {"ok": false, "error": "..."};
// ошибки SQL-функций (RAISE/CHECK/UNIQUE/FK) получают 400, прочие — 500.
package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"

	shclickhouse "project/shared/clickhouse"
	shkafka "project/shared/kafka"
	shmetrics "project/shared/metrics"
	shpostgres "project/shared/postgres"
	shredis "project/shared/redis"

	"github.com/jackc/pgx/v5/pgconn"
)

// maxBodySize — потолок размера тела запроса.
const maxBodySize = 16 << 20

type Server struct {
	pg  *shpostgres.Client
	ch  *shclickhouse.Client
	rds *shredis.Client
	ks  *shkafka.Client
}

func NewServer(pg *shpostgres.Client, ch *shclickhouse.Client, rds *shredis.Client, ks *shkafka.Client) *Server {
	return &Server{pg: pg, ch: ch, rds: rds, ks: ks}
}

// Routes регистрирует все ручки: функции postgres, writers clickhouse,
// хелперы redis и kafka.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	s.registerPostgres(mux)
	s.registerClickHouse(mux)
	s.registerRedis(mux)
	s.registerKafka(mux)
	// Метрики Prometheus: go/process-метрики + spectatura_service_info.
	mux.Handle("/metrics", shmetrics.Handler())
	return mux
}

type envelope struct {
	OK     bool   `json:"ok"`
	Result any    `json:"result"`
	Error  string `json:"error,omitempty"`
}

func respondJSON(w http.ResponseWriter, status int, body envelope) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("api: записать ответ: %v", err)
	}
}

func respondOK(w http.ResponseWriter, result any) {
	respondJSON(w, http.StatusOK, envelope{OK: true, Result: result})
}

func respondError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		status = http.StatusBadRequest
	}
	respondJSON(w, status, envelope{Error: err.Error()})
}

func call(w http.ResponseWriter, fn func() (any, error)) {
	result, err := fn()
	if err != nil {
		respondError(w, err)
		return
	}
	respondOK(w, result)
}

// decodeJSON читает тело запроса; пустое тело разрешено (ручки без аргументов),
// неизвестные поля — ошибка, чтобы опечатки в именах аргументов были видны.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	data, err := io.ReadAll(io.LimitReader(r.Body, maxBodySize))
	if err != nil {
		respondJSON(w, http.StatusBadRequest, envelope{Error: fmt.Sprintf("прочитать тело запроса: %v", err)})
		return false
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return true
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		respondJSON(w, http.StatusBadRequest, envelope{Error: fmt.Sprintf("некорректное тело запроса: %v", err)})
		return false
	}
	return true
}
