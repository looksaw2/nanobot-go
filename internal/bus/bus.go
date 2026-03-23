// Package bus implements the async message bus between channels and the agent.
package bus

import "strings"

// InboundMessage is a message received from a channel.
type InboundMessage struct {
	Channel   string
	ChatID    string
	SenderID  string
	Username  string
	Content   string
	MediaURLs []string
	ReplyTo   string
	Metadata  map[string]interface{}
}

// SessionKey returns the session identifier "channel:chat_id".
func (m InboundMessage) SessionKey() string {
	return m.Channel + ":" + m.ChatID
}

// OutboundMessage is a message to be sent to a channel.
type OutboundMessage struct {
	Channel  string
	ChatID   string
	Content  string
	ReplyTo  string
	Metadata map[string]interface{}
	// For streaming
	StreamDelta bool
	StreamEnd   bool
}

// Bus is the async message bus connecting channels and the agent.
type Bus struct {
	inbound  chan InboundMessage
	outbound chan OutboundMessage
}

// NewBus creates a new message bus with buffered channels.
func NewBus(bufferSize int) *Bus {
	if bufferSize <= 0 {
		bufferSize = 100
	}
	return &Bus{
		inbound:  make(chan InboundMessage, bufferSize),
		outbound: make(chan OutboundMessage, bufferSize),
	}
}

// PublishInbound sends a message to the agent.
func (b *Bus) PublishInbound(msg InboundMessage) {
	b.inbound <- msg
}

// ConsumeInbound receives a message from the bus (blocking).
// Returns false if the bus is closed.
func (b *Bus) ConsumeInbound() (InboundMessage, bool) {
	msg, ok := <-b.inbound
	return msg, ok
}

// PublishOutbound sends a message from the agent to a channel.
func (b *Bus) PublishOutbound(msg OutboundMessage) {
	b.outbound <- msg
}

// ConsumeOutbound receives an outbound message (blocking).
func (b *Bus) ConsumeOutbound() (OutboundMessage, bool) {
	msg, ok := <-b.outbound
	return msg, ok
}

// OutboundChan returns the outbound channel for select statements.
func (b *Bus) OutboundChan() <-chan OutboundMessage {
	return b.outbound
}

// InboundChan returns the inbound channel for select statements.
func (b *Bus) InboundChan() <-chan InboundMessage {
	return b.inbound
}

// Close shuts down the bus.
func (b *Bus) Close() {
	close(b.inbound)
}

// ParseSessionKey splits "channel:chat_id" into its parts.
func ParseSessionKey(key string) (channel, chatID string) {
	if idx := strings.Index(key, ":"); idx >= 0 {
		return key[:idx], key[idx+1:]
	}
	return "cli", key
}
