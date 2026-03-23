// Package channels manages all active channels.
package channels

import (
	"log"
	"sync"

	"nanobot-go/internal/bus"
)

// Manager coordinates all active channels.
type Manager struct {
	channels []Channel
	bus      *bus.Bus
	wg       sync.WaitGroup
}

// NewManager creates a new channel manager.
func NewManager(b *bus.Bus) *Manager {
	return &Manager{bus: b}
}

// Register adds a channel to the manager.
func (m *Manager) Register(ch Channel) {
	m.channels = append(m.channels, ch)
}

// StartAll starts all registered channels.
func (m *Manager) StartAll() {
	for _, ch := range m.channels {
		m.wg.Add(1)
		go func(c Channel) {
			defer m.wg.Done()
			log.Printf("Starting channel: %s", c.Name())
			if err := c.Start(m.bus); err != nil {
				log.Printf("Channel %s error: %v", c.Name(), err)
			}
		}(ch)
	}
}

// StopAll stops all registered channels.
func (m *Manager) StopAll() {
	for _, ch := range m.channels {
		ch.Stop()
	}
}

// Wait blocks until all channels have stopped.
func (m *Manager) Wait() {
	m.wg.Wait()
}

// Send delivers a message to a specific channel.
func (m *Manager) Send(channelName, chatID, content string) error {
	for _, ch := range m.channels {
		if ch.Name() == channelName {
			return ch.Send(chatID, content)
		}
	}
	// Fall back to bus
	m.bus.PublishOutbound(bus.OutboundMessage{
		Channel: channelName,
		ChatID:  chatID,
		Content: content,
	})
	return nil
}
