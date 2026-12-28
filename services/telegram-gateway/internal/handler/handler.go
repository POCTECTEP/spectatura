package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type CommandHandler func(msg *tgbotapi.Message)

type Handler struct {
	bot      *tgbotapi.BotAPI
	apiURL   string
	client   *http.Client
	commands map[string]CommandHandler
}

func New(bot *tgbotapi.BotAPI, apiURL string) *Handler {
	h := &Handler{
		bot:    bot,
		apiURL: apiURL,
		client: &http.Client{Timeout: 5 * time.Second},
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
	h.sendEventToAPI(msg, "start_bot")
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

func (h *Handler) sendEventToAPI(msg *tgbotapi.Message, action string) {
	event := map[string]any{
		"user_id":  msg.From.ID,
		"action":   action,
		"username": msg.From.UserName,
	}
	payload, _ := json.Marshal(event)

	resp, err := h.client.Post(h.apiURL, "application/json", bytes.NewBuffer(payload))
	if err != nil {
		log.Printf("failed to send event to api: %v", err)
		h.sendReply(msg.Chat.ID, "Сервис временно недоступен.")
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("api returned non-200 status: %d", resp.StatusCode)
		h.sendReply(msg.Chat.ID, "Ошибка при обработке запроса.")
		return
	}

	log.Printf("event successfully sent to api: user_id=%d action=%s", msg.From.ID, action)

	if action == "start_bot" {
		h.sendReply(msg.Chat.ID, "привет")
	} else {
		h.sendReply(msg.Chat.ID, fmt.Sprintf("Выполнено действие: %s", action))
	}
}

func (h *Handler) sendReply(chatID int64, text string) {
	reply := tgbotapi.NewMessage(chatID, text)
	if _, err := h.bot.Send(reply); err != nil {
		log.Printf("failed to send message to chat_id=%d: %v", chatID, err)
	}
}
