// Package channels implements the CLI channel for interactive terminal usage.
package channels

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"sync"

	"nanobot-go/internal/bus"
)

// CLIChannel provides interactive terminal input/output.
type CLIChannel struct {
	bus      *bus.Bus
	done     chan struct{}
	mu       sync.Mutex
	chatID   string

	// For collecting streaming output
	streamBuf strings.Builder
	streaming bool
}

// NewCLIChannel creates a new CLI channel.
func NewCLIChannel() *CLIChannel {
	return &CLIChannel{
		chatID: "direct",
		done:   make(chan struct{}),
	}
}

func (c *CLIChannel) Name() string { return "cli" }

// Start begins the interactive CLI session.
// It reads from stdin and writes to stdout.
func (c *CLIChannel) Start(b *bus.Bus) error {
	c.bus = b

	// Start output handler
	go c.handleOutbound()

	// Read input from stdin
	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("\n\033[1;36m>\033[0m ")
		if !scanner.Scan() {
			break
		}
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}
		if isExitCommand(input) {
			fmt.Println("Goodbye!")
			break
		}

		b.PublishInbound(bus.InboundMessage{
			Channel:  "cli",
			ChatID:   c.chatID,
			SenderID: "user",
			Content:  input,
		})
	}

	c.Stop()
	return nil
}

func (c *CLIChannel) handleOutbound() {
	for {
		select {
		case <-c.done:
			return
		case msg, ok := <-c.bus.OutboundChan():
			if !ok {
				return
			}
			if msg.Channel != "cli" {
				continue
			}
			c.printResponse(msg)
		}
	}
}

func (c *CLIChannel) printResponse(msg bus.OutboundMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if msg.StreamDelta {
		if !c.streaming {
			fmt.Print("\n\033[1;32mAssistant:\033[0m ")
			c.streaming = true
		}
		fmt.Print(msg.Content)
		return
	}

	if msg.StreamEnd {
		if c.streaming {
			fmt.Println()
			c.streaming = false
		}
		return
	}

	if c.streaming {
		fmt.Println()
		c.streaming = false
	}

	if msg.Content != "" {
		fmt.Printf("\n\033[1;32mAssistant:\033[0m %s\n", msg.Content)
	}
}

// Stop shuts down the CLI channel.
func (c *CLIChannel) Stop() {
	select {
	case <-c.done:
	default:
		close(c.done)
	}
}

// Send delivers a message to the CLI output.
func (c *CLIChannel) Send(chatID, content string) error {
	if c.bus != nil {
		c.bus.PublishOutbound(bus.OutboundMessage{
			Channel: "cli",
			ChatID:  chatID,
			Content: content,
		})
	}
	return nil
}

func isExitCommand(s string) bool {
	lower := strings.ToLower(s)
	exitCmds := []string{"exit", "quit", "/exit", "/quit", ":q"}
	for _, cmd := range exitCmds {
		if lower == cmd {
			return true
		}
	}
	return false
}
