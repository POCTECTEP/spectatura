package config

import (
	"fmt"
	"os"
	"project/shared/env"
)

type Config struct {
	TelegramToken string
	ProxyURL      string
	APIURL        string
}

func Load() (*Config, error) {
	env.Load()

	token := os.Getenv("TELEGRAM_BOT_API_TOKEN")
	if token == "" {
		return nil, fmt.Errorf("TELEGRAM_BOT_API_TOKEN environment variable is required")
	}

	var proxyURL string
	proxyHost := os.Getenv("PROXY_HOST")
	proxyPort := os.Getenv("PROXY_PORT")
	if proxyHost != "" && proxyPort != "" {
		proxyURL = fmt.Sprintf("http://%s:%s", proxyHost, proxyPort)
	}

	apiHost := os.Getenv("API_GATEWAY_HOST")
	if apiHost == "" {
		apiHost = "localhost"
	}
	apiPort := os.Getenv("API_GATEWAY_PORT")
	if apiPort == "" {
		apiPort = "8080"
	}
	apiURL := fmt.Sprintf("http://%s:%s/event", apiHost, apiPort)

	return &Config{
		TelegramToken: token,
		ProxyURL:      proxyURL,
		APIURL:        apiURL,
	}, nil
}
