// Command app — точка входа api-gateway.
//
// Поднимает HTTP-сервер с ручками формата table/action: аргументы функций
// подаются телами запросов, вызываются обёртки shared-компонентов
// (postgres-функции, batch-writers clickhouse, хелперы redis, kafka).
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	shclickhouse "project/shared/clickhouse"
	shkafka "project/shared/kafka"
	shmetrics "project/shared/metrics"
	shpostgres "project/shared/postgres"
	shredis "project/shared/redis"

	"project/services/api-gateway/internal/api"
	"project/services/api-gateway/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	shmetrics.SetServiceInfo("api-gateway")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pg, err := shpostgres.NewClient(ctx, cfg.PostgresDSN, 10)
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	defer pg.Close()

	ch, err := shclickhouse.NewClient(ctx, cfg.ClickHouseAddr, cfg.ClickHouseDB, cfg.ClickHouseUser, cfg.ClickHousePassword)
	if err != nil {
		log.Fatalf("clickhouse: %v", err)
	}
	defer ch.Close()

	rds, err := shredis.NewClient(ctx, cfg.RedisAddr, cfg.RedisPassword)
	if err != nil {
		log.Fatalf("redis: %v", err)
	}
	defer rds.Close()

	ks := shkafka.NewClient(strings.Split(cfg.KafkaBroker, ","))

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.NewServer(pg, ch, rds, ks).Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()

	log.Printf("api-gateway слушает %s", cfg.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server: %v", err)
	}
}
