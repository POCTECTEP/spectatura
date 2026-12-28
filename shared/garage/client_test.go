package garage

import (
	"context"
	"strings"
	"testing"
)

// Фиктивные значения для юнит-тестов (реальные ключи не используются).
const (
	testEndpoint  = "http://127.0.0.1:3900"
	testKeyID     = "test-key-id"
	testKeySecret = "test-key-secret"
)

func TestNewClientRequiresFields(t *testing.T) {
	full := Config{
		Endpoint:  testEndpoint,
		Region:    "garage",
		AccessKey: testKeyID,
		SecretKey: testKeySecret,
	}
	cases := []struct {
		name    string
		mutate  func(*Config)
		wantErr string
	}{
		{"пустой endpoint", func(c *Config) { c.Endpoint = "" }, "GARAGE_HOST"},
		{"пустой ключ доступа", func(c *Config) { c.AccessKey = "" }, "GARAGE_DEFAULT_ACCESS_KEY"},
		{"пустой секретный ключ", func(c *Config) { c.SecretKey = "" }, "GARAGE_DEFAULT_SECRET_KEY"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := full
			tc.mutate(&cfg)
			cl, err := NewClient(context.Background(), cfg)
			if err == nil {
				t.Fatalf("ожидалась ошибка, клиент создан: %v", cl)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("ошибка %q не содержит %q", err, tc.wantErr)
			}
		})
	}
}

func TestNewClientOK(t *testing.T) {
	cl, err := NewClient(context.Background(), Config{
		Endpoint:  testEndpoint,
		Region:    "garage",
		AccessKey: testKeyID,
		SecretKey: testKeySecret,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if cl == nil {
		t.Fatal("клиент не создан")
	}
}

func TestNewClientDefaultRegion(t *testing.T) {
	// пустой Region не должен мешать созданию клиента
	cl, err := NewClient(context.Background(), Config{
		Endpoint:  testEndpoint,
		AccessKey: testKeyID,
		SecretKey: testKeySecret,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if cl == nil {
		t.Fatal("клиент не создан")
	}
}

func TestNewClientFromEnv(t *testing.T) {
	t.Setenv("GARAGE_HOST", "garage")
	t.Setenv("GARAGE_PORT", "3900")
	t.Setenv("GARAGE_S3_REGION", "garage")
	t.Setenv("GARAGE_DEFAULT_ACCESS_KEY", testKeyID)
	t.Setenv("GARAGE_DEFAULT_SECRET_KEY", testKeySecret)

	cl, err := NewClientFromEnv(context.Background())
	if err != nil {
		t.Fatalf("NewClientFromEnv: %v", err)
	}
	if cl == nil {
		t.Fatal("клиент не создан")
	}

	// без GARAGE_HOST клиент создаться не должен
	t.Setenv("GARAGE_HOST", "")
	if _, err := NewClientFromEnv(context.Background()); err == nil {
		t.Fatal("ожидалась ошибка при пустом GARAGE_HOST")
	}
}
