// Package collector собирает актуальные данные с внешнего API Standoff 2.
package collector

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// urlEnvVar — переменная .env, в которой лежит полный URL запроса к внешнему
// API Standoff 2. Авторизация вшита прямо в строку URL, поэтому запрос
// выполняется как есть, без дополнительных заголовков или query-параметров.
// ВНИМАНИЕ: URL содержит учётные данные — не логировать его как есть.
const urlEnvVar = "EXTERNAL_STANDOFF2_API_TOKEN"

// httpClient с таймаутом: зависший внешний API не должен подвешивать
// вызывающую горутину навсегда.
var httpClient = &http.Client{Timeout: 30 * time.Second}

// CollectActualData читает URL из EXTERNAL_STANDOFF2_API_TOKEN, выполняет к
// нему GET-запрос и возвращает тело ответа как JSON (json.RawMessage,
// валидируется через json.Valid).
func CollectActualData() (json.RawMessage, error) {
	rawURL := os.Getenv(urlEnvVar)
	if rawURL == "" {
		return nil, fmt.Errorf("collector: %s is not set", urlEnvVar)
	}

	resp, err := httpClient.Get(rawURL)
	if err != nil {
		return nil, fmt.Errorf("collector: request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("collector: failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("collector: unexpected status %s", resp.Status)
	}
	if !json.Valid(body) {
		return nil, fmt.Errorf("collector: response is not valid JSON")
	}

	return json.RawMessage(body), nil
}
