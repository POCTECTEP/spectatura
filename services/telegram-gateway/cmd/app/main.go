package main

import (
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"project/services/telegram-gateway/internal/config"
	"project/services/telegram-gateway/internal/handler"
)

// serviceID — id сервиса Telegram в таблице services (seed: containers/init/postgres/01-init.sql).
const serviceID = 1

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	// 1. Настраиваем HTTP-клиент с прокси (если он задан)
	var bot *tgbotapi.BotAPI
	if cfg.ProxyURL != "" {
		proxyURL, err := url.Parse(cfg.ProxyURL)
		if err != nil {
			log.Fatalf("invalid proxy url: %v", err)
		}

		transport := &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
		}
		client := &http.Client{
			Transport: transport,
		}

		log.Printf("using proxy: %s", cfg.ProxyURL)
		bot, err = tgbotapi.NewBotAPIWithClient(cfg.TelegramToken, tgbotapi.APIEndpoint, client)
		if err != nil {
			log.Fatalf("failed to initialize telegram bot with proxy: %v", err)
		}
	} else {
		// Без прокси
		bot, err = tgbotapi.NewBotAPI(cfg.TelegramToken)
		if err != nil {
			log.Fatalf("failed to initialize telegram bot: %v", err)
		}
	}

	bot.Debug = false
	log.Printf("telegram bot authorized on account @%s", bot.Self.UserName)

	h := handler.New(bot, cfg.APIBaseURL, serviceID)

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	updates := bot.GetUpdatesChan(u)

	log.Println("telegram-gateway service started, waiting for updates...")

	go func() {
		for update := range updates {
			h.HandleUpdate(update)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("telegram-gateway service shutting down")
	bot.StopReceivingUpdates()
}
