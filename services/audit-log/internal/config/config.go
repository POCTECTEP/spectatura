package config

import (
	"fmt"
	"os"

	"project/shared/env"
)

type Config struct {
	ClickHouseAddr     string
	ClickHouseDB       string
	ClickHouseUser     string
	ClickHousePassword string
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

	// CLICKHOUSE_ADDR — нативный TCP-порт (9000), приходит готовой строкой
	// из common-env; для локального запуска собирается из
	// CLICKHOUSE_HOST/CLICKHOUSE_PORT_1 (см. маппинг портов в docker-compose).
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

	// KAFKA_BROKER — готовый адрес из common-env; для локального запуска
	// собирается из KAFKA_HOST/KAFKA_PORT (внешний advertised-листнер брокера).
	kafkaBroker := os.Getenv("KAFKA_BROKER")
	if kafkaBroker == "" {
		if err := required("KAFKA_HOST", "KAFKA_PORT"); err != nil {
			return nil, err
		}
		kafkaBroker = os.Getenv("KAFKA_HOST") + ":" + os.Getenv("KAFKA_PORT")
	}

	return &Config{
		ClickHouseAddr:     chAddr,
		ClickHouseDB:       os.Getenv("CLICKHOUSE_NAME"),
		ClickHouseUser:     os.Getenv("CLICKHOUSE_USER"),
		ClickHousePassword: os.Getenv("CLICKHOUSE_PASSWORD"),
		KafkaBroker:        kafkaBroker,
	}, nil
}
