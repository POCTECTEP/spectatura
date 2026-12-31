package registration

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	kafkago "github.com/segmentio/kafka-go"
)

func TestParseMessage(t *testing.T) {
	cases := []struct {
		name    string
		value   string
		wantErr string // подстрока ожидаемой ошибки; пусто — ошибки не ждём
		check   func(t *testing.T, m Message)
	}{
		{
			name:  "полный JSON с username",
			value: `{"service_id":1,"external_user_id":123456789,"username":"artyom","truth_language":"ru"}`,
			check: func(t *testing.T, m Message) {
				if m.ServiceID != 1 || m.ExternalUserID != 123456789 || m.TruthLanguage != "ru" {
					t.Errorf("fields = %+v", m)
				}
				if m.Username == nil || *m.Username != "artyom" {
					t.Errorf("username = %v, want pointer to \"artyom\"", m.Username)
				}
			},
		},
		{
			name:  "username null — допустим (нет имени в Telegram)",
			value: `{"service_id":1,"external_user_id":42,"username":null,"truth_language":"en"}`,
			check: func(t *testing.T, m Message) {
				if m.Username != nil {
					t.Errorf("username = %q, want nil (NULL)", *m.Username)
				}
			},
		},
		{
			name:    "username отсутствует — нарушение контракта",
			value:   `{"service_id":1,"external_user_id":42,"truth_language":"en"}`,
			wantErr: "username is required",
		},
		{
			name:    "username не строка и не null",
			value:   `{"service_id":1,"external_user_id":42,"username":123,"truth_language":"en"}`,
			wantErr: "expected string or null",
		},
		{name: "не JSON", value: `{`, wantErr: "invalid json"},
		{
			name:    "service_id отсутствует",
			value:   `{"external_user_id":42,"username":null,"truth_language":"en"}`,
			wantErr: "service_id",
		},
		{
			name:    "service_id неположительный",
			value:   `{"service_id":0,"external_user_id":42,"username":null,"truth_language":"en"}`,
			wantErr: "service_id",
		},
		{
			name:    "external_user_id отсутствует",
			value:   `{"service_id":1,"username":null,"truth_language":"en"}`,
			wantErr: "external_user_id",
		},
		{
			name:    "truth_language пустой",
			value:   `{"service_id":1,"external_user_id":42,"username":null,"truth_language":""}`,
			wantErr: "truth_language is required",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, err := ParseMessage([]byte(c.value))
			if c.wantErr != "" {
				if err == nil {
					t.Fatalf("ParseMessage = %+v, want error containing %q", m, c.wantErr)
				}
				if !strings.Contains(err.Error(), c.wantErr) {
					t.Errorf("error = %q, want containing %q", err.Error(), c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			c.check(t, m)
		})
	}
}

func TestIsPermanentPGError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"foreign key violation", &pgconn.PgError{Code: "23503"}, true},
		{"not null violation", &pgconn.PgError{Code: "23502"}, true},
		{"check violation", &pgconn.PgError{Code: "23514"}, true},
		{"data exception", &pgconn.PgError{Code: "22001"}, true},
		{"обёрнутая FK-ошибка", fmt.Errorf("exec: %w", &pgconn.PgError{Code: "23503"}), true},
		{"connection failure", &pgconn.PgError{Code: "08006"}, false},
		{"deadlock", &pgconn.PgError{Code: "40P01"}, false},
		{"query timeout", &pgconn.PgError{Code: "57014"}, false},
		{"не PG-ошибка", errors.New("boom"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := isPermanentPGError(c.err); got != c.want {
				t.Errorf("isPermanentPGError(%v) = %v, want %v", c.err, got, c.want)
			}
		})
	}
}

// Невалидное сообщение пропускается без обращения к PostgreSQL: Consumer
// с nil-клиентом не должен падать на skip-пути.
func TestHandleSkipsInvalid(t *testing.T) {
	consumer := NewConsumer(nil)
	msg := kafkago.Message{Topic: "user-registration", Partition: 0, Offset: 1, Value: []byte(`{`)}
	if err := consumer.Handle(context.Background(), msg); err != nil {
		t.Errorf("Handle на невалидном сообщении = %v, want nil (пропуск с коммитом офсета)", err)
	}
}
