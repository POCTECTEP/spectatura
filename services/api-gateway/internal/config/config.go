package config

import (
	"fmt"
	"os"

	"project/shared/env"
)

type Config struct {
	Addr               string
	PostgresDSN        string
	ClickHouseAddr     string
	ClickHouseDB       string
	ClickHouseUser     string
	ClickHousePassword string
	RedisAddr          string
	RedisPassword      string
	KafkaBroker        string
}

// Load читает настройки из окружения; shared/env подхватывает .env из корня
// проекта (обход дерева вверх от каталога запуска).
func Load() (*Config, error) {
	env.Load()

	required := func(names ...string) error {
		for _, name := range names {
			if os.Getenv(name) == "" {
				return fmt.Errorf("%s environment variable is required", name)
			}
		}
		return nil
	}

	// Внутри compose-сети адреса приходят готовыми строками из common-env
	// (POSTGRES_DSN, CLICKHOUSE_ADDR, REDIS_ADDR); для локального запуска
	// они собираются по частям из .env.
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		if err := required("POSTGRES_HOST", "POSTGRES_PORT", "POSTGRES_USER", "POSTGRES_NAME"); err != nil {
			return nil, err
		}
		dsn = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
			os.Getenv("POSTGRES_USER"), os.Getenv("POSTGRES_PASSWORD"),
			os.Getenv("POSTGRES_HOST"), os.Getenv("POSTGRES_PORT"), os.Getenv("POSTGRES_NAME"))
	}

	// CLICKHOUSE_ADDR — нативный TCP-порт (9000); CLICKHOUSE_PORT_2 — HTTP (8123),
	// см. маппинг портов в docker-compose.yml.
	chAddr := os.Getenv("CLICKHOUSE_ADDR")
	if chAddr == "" {
		if err := required("CLICKHOUSE_HOST", "CLICKHOUSE_PORT_1"); err != nil {
			return nil, err
		}
		chAddr = os.Getenv("CLICKHOUSE_HOST") + ":" + os.Getenv("CLICKHOUSE_PORT_1")
	}
	if err := required("CLICKHOUSE_USER", "CLICKHOUSE_NAME"); err != nil {
		return nil, err
	}

	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		if err := required("REDIS_HOST", "REDIS_PORT"); err != nil {
			return nil, err
		}
		redisAddr = os.Getenv("REDIS_HOST") + ":" + os.Getenv("REDIS_PORT")
	}

	// KAFKA_BROKER — готовый адрес из common-env; для локального запуска
	// собирается из KAFKA_HOST/KAFKA_PORT (внешний advertised-листнер брокера).
	kafkaBroker := os.Getenv("KAFKA_BROKER")
	if kafkaBroker == "" {
		if err := required("KAFKA_HOST", "KAFKA_PORT"); err != nil {
			return nil, err
		}
		kafkaBroker = os.Getenv("KAFKA_HOST") + ":" + os.Getenv("KAFKA_PORT")
	}

	port := os.Getenv("API_GATEWAY_PORT")
	if port == "" {
		port = "8080"
	}

	return &Config{
		Addr:               ":" + port,
		PostgresDSN:        dsn,
		ClickHouseAddr:     chAddr,
		ClickHouseDB:       os.Getenv("CLICKHOUSE_NAME"),
		ClickHouseUser:     os.Getenv("CLICKHOUSE_USER"),
		ClickHousePassword: os.Getenv("CLICKHOUSE_PASSWORD"),
		RedisAddr:          redisAddr,
		RedisPassword:      os.Getenv("REDIS_PASSWORD"),
		KafkaBroker:        kafkaBroker,
	}, nil
}
