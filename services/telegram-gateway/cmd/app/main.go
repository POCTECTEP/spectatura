package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	shmetrics "project/shared/metrics"

	"project/services/telegram-gateway/internal/config"
	"project/services/telegram-gateway/internal/handler"
)

// serviceID — id сервиса Telegram в таблице services (seed: containers/init/postgres/01-init.sql).
const serviceID = 1

// metricsAddr — адрес маленького HTTP-сервера с /metrics;
// порт внутри контейнера, наружу не публикуется.
const metricsAddr = ":8080"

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

	shmetrics.SetServiceInfo("telegram-gateway")
	metricsSrv := shmetrics.Server(metricsAddr)
	go func() {
		log.Printf("telegram-gateway metrics server listening on %s", metricsAddr)
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("metrics server: %v", err)
		}
	}()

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

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := metricsSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("metrics shutdown: %v", err)
	}
}
