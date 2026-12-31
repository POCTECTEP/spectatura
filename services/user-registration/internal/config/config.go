package config

import (
	"fmt"
	"os"

	"project/shared/env"
)

type Config struct {
	PostgresDSN string
	KafkaBroker string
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

	// POSTGRES_DSN — готовая строка из common-env; для локального запуска
	// собирается по частям из .env (как в api-gateway).
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		if err := required("POSTGRES_HOST", "POSTGRES_PORT", "POSTGRES_USER", "POSTGRES_NAME"); err != nil {
			return nil, err
		}
		dsn = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
			os.Getenv("POSTGRES_USER"), os.Getenv("POSTGRES_PASSWORD"),
			os.Getenv("POSTGRES_HOST"), os.Getenv("POSTGRES_PORT"), os.Getenv("POSTGRES_NAME"))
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
		PostgresDSN: dsn,
		KafkaBroker: kafkaBroker,
	}, nil
}
