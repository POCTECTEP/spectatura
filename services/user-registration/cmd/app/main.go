// Command app — точка входа сервиса user-registration.
//
// Потребляет сообщения топика user-registration и регистрирует пользователей
// в PostgreSQL (shared/postgres.UsersRegister). language_id в сообщении нет —
// его выставляет БД (DEFAULT колонки users.language_id — 1/en). Офсет
// коммитится только после успешной записи (at-least-once: после падения
// сообщение может быть перечитано — users_register идемпотентна, дубликат
// (service_id, external_user_id) — no-op).
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	kafkago "github.com/segmentio/kafka-go"

	shkafka "project/shared/kafka"
	shmetrics "project/shared/metrics"
	shpostgres "project/shared/postgres"

	"project/services/user-registration/internal/config"
	"project/services/user-registration/internal/registration"
)

const (
	topicUserRegistration = "user-registration"
	groupUserRegistration = "user-registration"

	// metricsAddr — адрес маленького HTTP-сервера с /metrics;
	// порт внутри контейнера, наружу не публикуется.
	metricsAddr = ":8080"

	// restartBackoff — пауза перед перезапуском цикла потребления после ошибки,
	// чтобы не горя циклиться при недоступных PostgreSQL или Kafka.
	restartBackoff = 5 * time.Second

	// pgMaxConns — предел пула соединений PostgreSQL.
	pgMaxConns = 10
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pg, err := shpostgres.NewClient(ctx, cfg.PostgresDSN, pgMaxConns)
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	defer pg.Close()

	ks := shkafka.NewClient(strings.Split(cfg.KafkaBroker, ","))
	consumer := registration.NewConsumer(pg)

	shmetrics.SetServiceInfo("user-registration")
	metricsSrv := shmetrics.Server(metricsAddr)
	go func() {
		log.Printf("user-registration metrics server listening on %s", metricsAddr)
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("metrics server: %v", err)
		}
	}()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := metricsSrv.Shutdown(shutdownCtx); err != nil {
			log.Printf("metrics shutdown: %v", err)
		}
	}()

	log.Printf("user-registration service started: consuming topic %q (group %q)", topicUserRegistration, groupUserRegistration)
	for {
		err := ks.ListenAndExecute(ctx, topicUserRegistration, groupUserRegistration, func(msg kafkago.Message) error {
			return consumer.Handle(ctx, msg)
		})
		// err == nil бывает только при отмене контекста — штатное завершение.
		if err == nil || ctx.Err() != nil {
			break
		}
		log.Printf("user-registration consumption loop stopped: %v", err)
		select {
		case <-ctx.Done():
		case <-time.After(restartBackoff):
		}
	}
	log.Println("user-registration service shutting down")
}
