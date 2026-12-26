package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"project/shared/postgres"
)

func main() {
	// Создаем контекст для корректного завершения работы
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 1. Получаем DSN (строку подключения) из переменных окружения
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		// Фолбэк для локального запуска (без Docker), чтобы ты мог просто запустить go run
		// Обрати внимание: порт 6010, юзер postgres, база production
		dsn = "postgres://postgres:postgres@localhost:6010/production?sslmode=disable"
	}

	// 2. Подключаемся к Postgres (10 соединений в пуле)
	db, err := postgres.NewClient(ctx, dsn, 10)
	if err != nil {
		log.Fatalf("failed to connect to postgres: %v", err)
	}
	defer db.Close()
	log.Println("successfully connected to postgres")

	// 3. Делаем тестовый запрос к таблице games
	log.Println("fetching games from database...")
	rows, err := db.Query(ctx, "SELECT game_id, game_name FROM games")
	if err != nil {
		log.Fatalf("failed to execute query: %v", err)
	}

	// 4. Выводим результат в лог
	if len(rows) == 0 {
		log.Println("no games found in database")
	} else {
		log.Printf("successfully fetched %d games:", len(rows))
		for _, row := range rows {
			// Так как мы используем map[string]any, приводим типы
			gameID := row["game_id"]
			gameName := row["game_name"]
			log.Printf("- id: %v, name: %v", gameID, gameName)
		}
	}

	log.Println("external-ingestion service is running...")

	// 5. Ждем сигнала на выключение (Ctrl+C)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("external-ingestion service shutting down")
}