// Command app — точка входа сервиса external-ingestion.
//
// Сейчас это ручной прогон: один запрос актуальных данных к внешнему API
// Standoff 2 и превью ответа в консоль, чтобы проверить, что коллектор
// работает. Позже здесь появится полноценный цикл сбора (Kafka/БД).
package main

import (
	"fmt"
	"log"

	"project/services/external-ingestion/internal/collector"
	"project/shared/env"
)

// previewLimit — сколько байт ответа печатать в консоль. Полный JSON рынка
// может быть очень большим, целиком его выводить не нужно.
const previewLimit = 500

func main() {
	// Подхватываем .env из корня проекта (обход дерева вверх от каталога запуска).
	env.Load()

	// URL с авторизацией лежит в EXTERNAL_STANDOFF2_API_TOKEN; коллектор сам
	// читает его из окружения и делает запрос.
	data, err := collector.CollectActualData()
	if err != nil {
		// ВНИМАНИЕ: текст ошибки от net/http может содержать URL вместе с
		// учётными данными (авторизация вшита в строку URL), поэтому это
		// только для локального вывода в консоль — в логи сервиса не печатать.
		log.Fatalf("collect actual data failed: %v", err)
	}

	preview := string(data)
	if len(preview) > previewLimit {
		preview = preview[:previewLimit] + fmt.Sprintf("... (всего %d байт)", len(data))
	}

	log.Printf("OK: получен валидный JSON, %d байт", len(data))
	log.Printf("превью: %s", preview)
}
