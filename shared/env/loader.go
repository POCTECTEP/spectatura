package env

import (
	"log"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

func Load() {
	dir, err := os.Getwd()
	if err != nil {
		log.Printf("failed to get working directory: %v", err)
		return
	}

	for {
		envPath := filepath.Join(dir, ".env")

		if _, err := os.Stat(envPath); err == nil {
			if err := godotenv.Load(envPath); err != nil {
				log.Printf("failed to load .env from %s: %v", envPath, err)
			} else {
				log.Printf("loaded environment variables from %s", envPath)
			}
			return
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	log.Println("no .env file found in directory tree, relying on system environment variables")
}
