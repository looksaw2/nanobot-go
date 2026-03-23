// Package channels implements the Telegram channel.
package channels

import (
	"fmt"
	"log"
	"strconv"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"nanobot-go/internal/bus"
)

// TelegramChannel handles Telegram bot messaging.
type TelegramChannel struct {
	bot       *tgbotapi.BotAPI
	allowFrom []int64
	done      chan struct{}
	busRef    *bus.Bus
}

// NewTelegramChannel creates a new Telegram channel.
func NewTelegramChannel(token string, allowFrom []int64) (*TelegramChannel, error) {
	bot, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		return nil, fmt.Errorf("creating Telegram bot: %w", err)
	}
	log.Printf("Telegram bot authorized as @%s", bot.Self.UserName)
	return &TelegramChannel{
		bot:       bot,
		allowFrom: allowFrom,
		done:      make(chan struct{}),
	}, nil
}

func (c *TelegramChannel) Name() string { return "telegram" }

// Start begins polling Telegram for updates.
func (c *TelegramChannel) Start(b *bus.Bus) error {
	c.busRef = b

	// Handle outbound messages
	go c.handleOutbound()

	// Poll for updates
	cfg := tgbotapi.NewUpdate(0)
	cfg.Timeout = 60
	updates := c.bot.GetUpdatesChan(cfg)

	for {
		select {
		case <-c.done:
			return nil
		case update, ok := <-updates:
			if !ok {
				return nil
			}
			if update.Message == nil {
				continue
			}
			c.handleUpdate(b, update)
		}
	}
}

func (c *TelegramChannel) handleUpdate(b *bus.Bus, update tgbotapi.Update) {
	msg := update.Message
	if msg == nil || msg.Text == "" {
		return
	}

	chatID := msg.Chat.ID
	userID := msg.From.ID

	// Check allow list
	if len(c.allowFrom) > 0 && !c.isAllowed(chatID) && !c.isAllowed(userID) {
		log.Printf("Telegram: rejecting message from chat %d, user %d", chatID, userID)
		return
	}

	b.PublishInbound(bus.InboundMessage{
		Channel:  "telegram",
		ChatID:   strconv.FormatInt(chatID, 10),
		SenderID: strconv.FormatInt(userID, 10),
		Username: msg.From.UserName,
		Content:  msg.Text,
	})
}

func (c *TelegramChannel) handleOutbound() {
	for {
		select {
		case <-c.done:
			return
		case msg, ok := <-c.busRef.OutboundChan():
			if !ok {
				return
			}
			if msg.Channel != "telegram" {
				continue
			}
			if err := c.Send(msg.ChatID, msg.Content); err != nil {
				log.Printf("Telegram send error: %v", err)
			}
		}
	}
}

// Stop shuts down the Telegram channel.
func (c *TelegramChannel) Stop() {
	c.bot.StopReceivingUpdates()
	select {
	case <-c.done:
	default:
		close(c.done)
	}
}

// Send delivers a message to a Telegram chat.
func (c *TelegramChannel) Send(chatID, content string) error {
	if content == "" {
		return nil
	}
	id, err := strconv.ParseInt(chatID, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid chat ID %q: %w", chatID, err)
	}

	// Split long messages (Telegram has a 4096 char limit)
	chunks := splitMessage(content, 4096)
	for _, chunk := range chunks {
		msg := tgbotapi.NewMessage(id, chunk)
		msg.ParseMode = "Markdown"
		if _, err := c.bot.Send(msg); err != nil {
			// Retry without markdown if it fails
			msg.ParseMode = ""
			if _, err2 := c.bot.Send(msg); err2 != nil {
				return fmt.Errorf("sending Telegram message: %w", err2)
			}
		}
	}
	return nil
}

func (c *TelegramChannel) isAllowed(id int64) bool {
	for _, allowed := range c.allowFrom {
		if allowed == id {
			return true
		}
	}
	return false
}

func splitMessage(text string, maxLen int) []string {
	if len(text) <= maxLen {
		return []string{text}
	}
	var chunks []string
	for len(text) > 0 {
		if len(text) <= maxLen {
			chunks = append(chunks, text)
			break
		}
		chunks = append(chunks, text[:maxLen])
		text = text[maxLen:]
	}
	return chunks
}
