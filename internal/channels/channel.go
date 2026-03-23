// Package channels defines the Channel interface and common types.
package channels

import "nanobot-go/internal/bus"

// Channel is the interface all messaging channels must implement.
type Channel interface {
	// Name returns the channel identifier (e.g., "telegram", "cli").
	Name() string
	// Start begins receiving messages and routing them to the bus.
	Start(b *bus.Bus) error
	// Stop shuts down the channel.
	Stop()
	// Send delivers a message to a specific chat.
	Send(chatID, content string) error
}
