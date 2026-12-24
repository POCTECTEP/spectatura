package env

import (
	"log"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

func Load() {
	// Получаем текущую директорию, откуда запущен процесс (например, services/telegram-gateway)
	dir, err := os.Getwd()
	if err != nil {
		log.Printf("failed to get working directory: %v", err)
		return
	}

	// Поднимаемся вверх по дереву папок, пока не найдем .env
	for {
		envPath := filepath.Join(dir, ".env")

		// Если файл существует
		if _, err := os.Stat(envPath); err == nil {
			if err := godotenv.Load(envPath); err != nil {
				log.Printf("failed to load .env from %s: %v", envPath, err)
			} else {
				log.Printf("loaded environment variables from %s", envPath)
			}
			return // Нашли и загрузили, выходим
		}

		// Если дошли до корня диска, а файла нет
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	log.Println("no .env file found in directory tree, relying on system environment variables")
}
