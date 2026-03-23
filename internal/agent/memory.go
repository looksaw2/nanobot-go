// Package agent handles memory management.
package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Memory manages MEMORY.md and HISTORY.md files.
type Memory struct {
	workspace string
}

// NewMemory creates a new Memory manager.
func NewMemory(workspace string) *Memory {
	return &Memory{workspace: workspace}
}

// MemoryPath returns the path to MEMORY.md.
func (m *Memory) MemoryPath() string {
	return filepath.Join(m.workspace, "MEMORY.md")
}

// HistoryPath returns the path to HISTORY.md.
func (m *Memory) HistoryPath() string {
	return filepath.Join(m.workspace, "HISTORY.md")
}

// ReadMemory returns the contents of MEMORY.md.
func (m *Memory) ReadMemory() string {
	data, err := os.ReadFile(m.MemoryPath())
	if err != nil {
		return ""
	}
	return string(data)
}

// ReadHistory returns the contents of HISTORY.md.
func (m *Memory) ReadHistory() string {
	data, err := os.ReadFile(m.HistoryPath())
	if err != nil {
		return ""
	}
	return string(data)
}

// AppendHistory adds an entry to HISTORY.md.
func (m *Memory) AppendHistory(entry string) error {
	path := m.HistoryPath()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("opening history file: %w", err)
	}
	defer f.Close()

	ts := time.Now().Format("2006-01-02 15:04")
	line := fmt.Sprintf("[%s] %s\n", ts, strings.TrimSpace(entry))
	_, err = f.WriteString(line)
	return err
}

// UpdateMemory replaces the contents of MEMORY.md.
func (m *Memory) UpdateMemory(content string) error {
	return os.WriteFile(m.MemoryPath(), []byte(content), 0644)
}

// ReadSkills reads all skill definitions from the workspace skills directory.
func (m *Memory) ReadSkills() string {
	skillsDir := filepath.Join(m.workspace, "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return ""
	}

	var sb strings.Builder
	for _, e := range entries {
		if e.IsDir() {
			// Look for SKILL.md in subdirectory
			skillFile := filepath.Join(skillsDir, e.Name(), "SKILL.md")
			if data, err := os.ReadFile(skillFile); err == nil {
				fmt.Fprintf(&sb, "## Skill: %s\n\n%s\n\n", e.Name(), string(data))
			}
		} else if strings.HasSuffix(e.Name(), ".md") {
			if data, err := os.ReadFile(filepath.Join(skillsDir, e.Name())); err == nil {
				name := strings.TrimSuffix(e.Name(), ".md")
				fmt.Fprintf(&sb, "## Skill: %s\n\n%s\n\n", name, string(data))
			}
		}
	}
	return sb.String()
}

// ReadHeartbeat returns the contents of HEARTBEAT.md.
func (m *Memory) ReadHeartbeat() string {
	path := filepath.Join(m.workspace, "HEARTBEAT.md")
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}
