// Package session manages conversation history as JSONL files.
package session

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Message is a single conversation message.
type Message struct {
	Role       string      `json:"role"`
	Content    interface{} `json:"content"`
	ToolCalls  interface{} `json:"tool_calls,omitempty"`
	ToolCallID string      `json:"tool_call_id,omitempty"`
	Name       string      `json:"name,omitempty"`
	Timestamp  string      `json:"timestamp,omitempty"`
}

// Session holds conversation state for a single chat.
type Session struct {
	Key             string
	Messages        []Message
	LastConsolidated int
	UpdatedAt       time.Time
}

// GetHistory returns the conversation history.
// If maxMessages == 0, returns all messages.
func (s *Session) GetHistory(maxMessages int) []Message {
	if maxMessages == 0 || len(s.Messages) <= maxMessages {
		return s.Messages
	}
	// Return last maxMessages messages, but align to legal boundaries:
	// never start mid tool-call sequence
	msgs := s.Messages[len(s.Messages)-maxMessages:]
	// Skip leading tool messages (they need an assistant message before them)
	for len(msgs) > 0 && msgs[0].Role == "tool" {
		msgs = msgs[1:]
	}
	return msgs
}

// Clear removes all messages.
func (s *Session) Clear() {
	s.Messages = nil
	s.LastConsolidated = 0
}

// Manager handles loading/saving sessions as JSONL files.
type Manager struct {
	workspace string
	sessions  map[string]*Session
	mu        sync.Mutex
}

// NewManager creates a new session manager.
func NewManager(workspace string) *Manager {
	return &Manager{
		workspace: workspace,
		sessions:  make(map[string]*Session),
	}
}

// GetOrCreate loads or creates a session for the given key.
// Key format: "channel:chat_id" (e.g., "telegram:12345", "cli:direct")
func (m *Manager) GetOrCreate(key string) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()

	if s, ok := m.sessions[key]; ok {
		return s
	}

	s := m.load(key)
	m.sessions[key] = s
	return s
}

// Save persists a session to disk.
func (m *Manager) Save(s *Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.save(s)
}

// Invalidate removes a session from the in-memory cache.
func (m *Manager) Invalidate(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, key)
}

func (m *Manager) sessionPath(key string) string {
	// Replace ":" with "_" to make a valid filename
	safe := strings.ReplaceAll(key, ":", "_")
	return filepath.Join(m.workspace, "sessions", safe+".jsonl")
}

func (m *Manager) load(key string) *Session {
	s := &Session{
		Key:       key,
		UpdatedAt: time.Now(),
	}

	path := m.sessionPath(key)
	f, err := os.Open(path)
	if err != nil {
		return s // New session
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024) // 1MB buffer per line
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		var msg Message
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			continue // Skip malformed lines
		}
		s.Messages = append(s.Messages, msg)
	}

	return s
}

func (m *Manager) save(s *Session) error {
	path := m.sessionPath(s.Key)

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("creating sessions dir: %w", err)
	}

	// Rewrite the entire file (not truly append-only, but simple and correct)
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("opening session file: %w", err)
	}
	defer f.Close()

	w := bufio.NewWriter(f)
	for _, msg := range s.Messages {
		data, err := json.Marshal(msg)
		if err != nil {
			continue
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
		if err := w.WriteByte('\n'); err != nil {
			return err
		}
	}

	return w.Flush()
}
