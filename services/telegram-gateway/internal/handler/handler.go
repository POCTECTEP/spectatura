package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const usersRegisterPath = "/users/register"

type CommandHandler func(msg *tgbotapi.Message)

type Handler struct {
	bot        *tgbotapi.BotAPI
	apiBaseURL string
	serviceID  int32
	client     *http.Client
	commands   map[string]CommandHandler
}

func New(bot *tgbotapi.BotAPI, apiBaseURL string, serviceID int32) *Handler {
	h := &Handler{
		bot:        bot,
		apiBaseURL: apiBaseURL,
		serviceID:  serviceID,
		client:     &http.Client{Timeout: 5 * time.Second},
	}

	h.commands = map[string]CommandHandler{
		"start": h.handleStart,
		"help":  h.handleHelp,
	}

	return h
}

func (h *Handler) HandleUpdate(update tgbotapi.Update) {
	if update.CallbackQuery != nil {
		h.handleCallback(update.CallbackQuery)
		return
	}

	if update.Message == nil {
		return
	}

	if update.Message.IsCommand() {
		cmd := update.Message.Command()
		if handler, ok := h.commands[cmd]; ok {
			handler(update.Message)
		} else {
			h.handleUnknown(update.Message)
		}
		return
	}

	h.handleText(update.Message)
}

func (h *Handler) handleStart(msg *tgbotapi.Message) {
	if msg.From == nil {
		log.Printf("start command without sender: chat_id=%d", msg.Chat.ID)
		return
	}

	if err := h.registerUser(msg.From); err != nil {
		log.Printf("register user %d: %v", msg.From.ID, err)
		h.sendReply(msg.Chat.ID, "Сервис временно недоступен.")
		return
	}

	h.sendReply(msg.Chat.ID, "привет")
}

func (h *Handler) handleHelp(msg *tgbotapi.Message) {
	text := "Доступные команды:\n/start - Начать работу\n/help - Помощь"
	h.sendReply(msg.Chat.ID, text)
}

func (h *Handler) handleUnknown(msg *tgbotapi.Message) {
	h.sendReply(msg.Chat.ID, "Неизвестная команда. Напишите /help")
}

func (h *Handler) handleText(msg *tgbotapi.Message) {
	h.sendReply(msg.Chat.ID, "Я пока не умею обрабатывать текст. Напишите /start")
}

func (h *Handler) handleCallback(query *tgbotapi.CallbackQuery) {
	log.Printf("callback received: data=%s from user=%d", query.Data, query.From.ID)

	// Без ответа на callback кнопка в клиенте Telegram остаётся висеть в состоянии загрузки.
	callbackCfg := tgbotapi.NewCallback(query.ID, "Обработано")
	h.bot.Request(callbackCfg)
}

// usersRegisterRequest — тело POST /users/register. language_id не отправляется:
// SQL-функция подставит 1 (en), пока поддержка языков не реализована.
type usersRegisterRequest struct {
	ServiceID      int32   `json:"service_id"`
	ExternalUserID int64   `json:"external_user_id"`
	Username       *string `json:"username"`
	TruthLanguage  string  `json:"truth_language"`
}

func (h *Handler) registerUser(user *tgbotapi.User) error {
	req := usersRegisterRequest{
		ServiceID:      h.serviceID,
		ExternalUserID: user.ID,
		TruthLanguage:  user.LanguageCode,
	}
	if user.UserName != "" {
		req.Username = &user.UserName
	}

	payload, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal register request: %w", err)
	}

	resp, err := h.client.Post(h.apiBaseURL+usersRegisterPath, "application/json", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("call api-gateway: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("api-gateway returned %d: %s", resp.StatusCode, bytes.TrimSpace(body))
	}
	return nil
}

func (h *Handler) sendReply(chatID int64, text string) {
	reply := tgbotapi.NewMessage(chatID, text)
	if _, err := h.bot.Send(reply); err != nil {
		log.Printf("failed to send message to chat_id=%d: %v", chatID, err)
	}
}
