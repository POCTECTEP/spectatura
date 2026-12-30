package auditlog

import (
	"context"
	"strings"
	"testing"
	"time"

	kafkago "github.com/segmentio/kafka-go"

	shclickhouse "project/shared/clickhouse"
)

func TestParseEntry(t *testing.T) {
	cases := []struct {
		name    string
		value   string
		wantErr string // подстрока ожидаемой ошибки; пусто — ошибки не ждём
		check   func(t *testing.T, e shclickhouse.AuditEntry)
	}{
		{
			name:  "полный JSON с duration",
			value: `{"timestamp":"2026-12-29T22:06:57.922+03:00","level":"info","source":"api-gateway","message":"user registered","duration":42}`,
			check: func(t *testing.T, e shclickhouse.AuditEntry) {
				want := time.Date(2026, 12, 29, 22, 6, 57, 922_000_000, time.FixedZone("", 3*3600))
				if !e.Timestamp.Equal(want) {
					t.Errorf("timestamp = %v, want %v", e.Timestamp, want)
				}
				if e.Duration == nil || *e.Duration != 42 {
					t.Errorf("duration = %v, want 42", e.Duration)
				}
				if e.Level != "info" || e.Source != "api-gateway" || e.Message != "user registered" {
					t.Errorf("fields = %+v", e)
				}
			},
		},
		{
			name:  "duration отсутствует — NULL",
			value: `{"timestamp":"2026-12-29T19:06:57Z","level":"warn","source":"s","message":"m"}`,
			check: func(t *testing.T, e shclickhouse.AuditEntry) {
				if e.Duration != nil {
					t.Errorf("duration = %v, want nil (NULL)", *e.Duration)
				}
			},
		},
		{
			name:  "duration null — то же, что отсутствие",
			value: `{"timestamp":"2026-12-29T19:06:57Z","level":"warn","source":"s","message":"m","duration":null}`,
			check: func(t *testing.T, e shclickhouse.AuditEntry) {
				if e.Duration != nil {
					t.Errorf("duration = %v, want nil (NULL)", *e.Duration)
				}
			},
		},
		{
			name:  "duration 0 — измерялась и равна нулю",
			value: `{"timestamp":"2026-12-29T19:06:57Z","level":"error","source":"s","message":"m","duration":0}`,
			check: func(t *testing.T, e shclickhouse.AuditEntry) {
				if e.Duration == nil || *e.Duration != 0 {
					t.Errorf("duration = %v, want pointer to 0", e.Duration)
				}
			},
		},
		{name: "не JSON", value: `{`, wantErr: "invalid json"},
		{name: "пустой timestamp", value: `{"level":"info","source":"s","message":"m"}`, wantErr: "timestamp is required"},
		{name: "битый timestamp", value: `{"timestamp":"не-дата","level":"info","source":"s","message":"m"}`, wantErr: "RFC3339"},
		{name: "пустой level", value: `{"timestamp":"2026-12-29T19:06:57Z","source":"s","message":"m"}`, wantErr: "level is required"},
		{name: "пустой source", value: `{"timestamp":"2026-12-29T19:06:57Z","level":"info","message":"m"}`, wantErr: "source is required"},
		{name: "пустой message", value: `{"timestamp":"2026-12-29T19:06:57Z","level":"info","source":"s"}`, wantErr: "message is required"},
		{name: "отрицательный duration", value: `{"timestamp":"2026-12-29T19:06:57Z","level":"info","source":"s","message":"m","duration":-1}`, wantErr: "invalid json"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, err := ParseEntry([]byte(c.value))
			if c.wantErr != "" {
				if err == nil {
					t.Fatalf("ParseEntry = %+v, want error containing %q", e, c.wantErr)
				}
				if !strings.Contains(err.Error(), c.wantErr) {
					t.Errorf("error = %q, want containing %q", err.Error(), c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			c.check(t, e)
		})
	}
}

// Невалидное сообщение пропускается без обращения к ClickHouse: Consumer
// с nil-клиентом не должен падать на skip-пути.
func TestHandleSkipsInvalid(t *testing.T) {
	consumer := NewConsumer(nil)
	msg := kafkago.Message{Topic: "audit-log", Partition: 0, Offset: 1, Value: []byte(`{`)}
	if err := consumer.Handle(context.Background(), msg); err != nil {
		t.Errorf("Handle на невалидном сообщении = %v, want nil (пропуск с коммитом офсета)", err)
	}
}
