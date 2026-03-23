// Package tools provides built-in tool implementations.
package tools

import (
	"fmt"
	"os"
	"strings"
	"sync"
)

// SendCallback is a function that sends a message to a channel.
type SendCallback func(channel, chatID, content string) error

// MessageTool sends messages to channels.
type MessageTool struct {
	sendCallback SendCallback
	channel      string
	chatID       string
	mu           sync.Mutex
	sentInTurn   bool
}

// NewMessageTool creates a new message tool.
func NewMessageTool(send SendCallback) *MessageTool {
	return &MessageTool{sendCallback: send}
}

func (t *MessageTool) Name() string { return "message" }

func (t *MessageTool) Description() string {
	return "Send a message to the current channel. Useful for sending intermediate updates or results while processing long tasks."
}

func (t *MessageTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"content": map[string]interface{}{
				"type":        "string",
				"description": "The message content to send.",
			},
			"channel": map[string]interface{}{
				"type":        "string",
				"description": "Target channel (optional, defaults to current).",
			},
			"chat_id": map[string]interface{}{
				"type":        "string",
				"description": "Target chat ID (optional, defaults to current).",
			},
		},
		"required": []string{"content"},
	}
}

func (t *MessageTool) Execute(args map[string]interface{}) (string, error) {
	content, _ := args["content"].(string)
	if content == "" {
		return "", fmt.Errorf("content is required")
	}

	t.mu.Lock()
	channel := t.channel
	chatID := t.chatID
	t.mu.Unlock()

	if ch, ok := args["channel"].(string); ok && ch != "" {
		channel = ch
	}
	if cid, ok := args["chat_id"].(string); ok && cid != "" {
		chatID = cid
	}

	if t.sendCallback != nil {
		if err := t.sendCallback(channel, chatID, content); err != nil {
			return "", fmt.Errorf("sending message: %w", err)
		}
	}

	t.mu.Lock()
	t.sentInTurn = true
	t.mu.Unlock()

	return "Message sent.", nil
}

// SetContext updates the routing context for the message tool.
func (t *MessageTool) SetContext(channel, chatID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.channel = channel
	t.chatID = chatID
}

// StartTurn resets the per-turn sent flag.
func (t *MessageTool) StartTurn() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sentInTurn = false
}

// SentInTurn returns true if a message was sent during this turn.
func (t *MessageTool) SentInTurn() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.sentInTurn
}

// SaveMemoryTool writes facts to MEMORY.md.
type SaveMemoryTool struct {
	MemoryPath string
}

func (t *SaveMemoryTool) Name() string { return "save_memory" }

func (t *SaveMemoryTool) Description() string {
	return "Save important information to long-term memory (MEMORY.md). Use this to remember facts, preferences, and patterns across conversations."
}

func (t *SaveMemoryTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"content": map[string]interface{}{
				"type":        "string",
				"description": "The information to save to memory.",
			},
			"section": map[string]interface{}{
				"type":        "string",
				"description": "Optional section heading to organize the memory under.",
			},
		},
		"required": []string{"content"},
	}
}

func (t *SaveMemoryTool) Execute(args map[string]interface{}) (string, error) {
	content, _ := args["content"].(string)
	if content == "" {
		return "", fmt.Errorf("content is required")
	}

	section, _ := args["section"].(string)

	// Read existing memory
	existing := ""
	if data, err := os.ReadFile(t.MemoryPath); err == nil {
		existing = string(data)
	}

	// Append new content
	var sb strings.Builder
	sb.WriteString(existing)
	if !strings.HasSuffix(existing, "\n") {
		sb.WriteString("\n")
	}
	if section != "" {
		fmt.Fprintf(&sb, "\n## %s\n\n%s\n", section, content)
	} else {
		fmt.Fprintf(&sb, "\n%s\n", content)
	}

	if err := os.WriteFile(t.MemoryPath, []byte(sb.String()), 0644); err != nil {
		return "", fmt.Errorf("writing memory: %w", err)
	}

	return "Memory saved.", nil
}

// helper used by filesystem.go
func writeFileContent(path, content string) error {
	return os.WriteFile(path, []byte(content), 0644)
}
