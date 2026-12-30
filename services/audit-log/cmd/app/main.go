// Command app — точка входа сервиса audit-log.
//
// Стримит все сообщения топика audit-log и сгружает их в ClickHouse:
// JSON-сообщение разбирается в AuditEntry и пишется в таблицу audit_log
// (shared/clickhouse.WriteAuditLog). Офсет коммитится только после успешной
// записи (at-least-once: после падения сообщение может быть перечитано —
// у MergeTree дедупликации нет).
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

	shclickhouse "project/shared/clickhouse"
	shkafka "project/shared/kafka"
	shmetrics "project/shared/metrics"

	"project/services/audit-log/internal/auditlog"
	"project/services/audit-log/internal/config"
)

const (
	topicAuditLog = "audit-log"
	groupAuditLog = "audit-log"

	// metricsAddr — адрес маленького HTTP-сервера с /metrics;
	// порт внутри контейнера, наружу не публикуется.
	metricsAddr = ":8080"

	// restartBackoff — пауза перед перезапуском цикла потребления после ошибки,
	// чтобы не горя циклиться при недоступных ClickHouse или Kafka.
	restartBackoff = 5 * time.Second
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ch, err := shclickhouse.NewClient(ctx, cfg.ClickHouseAddr, cfg.ClickHouseDB, cfg.ClickHouseUser, cfg.ClickHousePassword)
	if err != nil {
		log.Fatalf("clickhouse: %v", err)
	}
	defer ch.Close()

	ks := shkafka.NewClient(strings.Split(cfg.KafkaBroker, ","))
	consumer := auditlog.NewConsumer(ch)

	shmetrics.SetServiceInfo("audit-log")
	metricsSrv := shmetrics.Server(metricsAddr)
	go func() {
		log.Printf("audit-log metrics server listening on %s", metricsAddr)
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

	log.Printf("audit-log service started: consuming topic %q (group %q)", topicAuditLog, groupAuditLog)
	for {
		err := ks.ListenAndExecute(ctx, topicAuditLog, groupAuditLog, func(msg kafkago.Message) error {
			return consumer.Handle(ctx, msg)
		})
		// err == nil бывает только при отмене контекста — штатное завершение.
		if err == nil || ctx.Err() != nil {
			break
		}
		log.Printf("audit-log consumption loop stopped: %v", err)
		select {
		case <-ctx.Done():
		case <-time.After(restartBackoff):
		}
	}
	log.Println("audit-log service shutting down")
}
