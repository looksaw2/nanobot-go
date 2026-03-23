// Package config handles loading and saving configuration.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// DefaultConfigPath returns the default config file path.
func DefaultConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".nanobot", "config.json")
}

// DefaultWorkspacePath returns the default workspace path.
func DefaultWorkspacePath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".nanobot", "workspace")
}

// Load reads and parses the config file.
func Load(path string) (*Config, error) {
	if path == "" {
		path = DefaultConfigPath()
	}
	path = expandHome(path)

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("config file not found at %s — run 'nanobot onboard' to initialize", path)
		}
		return nil, fmt.Errorf("reading config: %w", err)
	}

	cfg := DefaultConfig()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	// Expand home in workspace path
	cfg.Agents.Defaults.Workspace = expandHome(cfg.Agents.Defaults.Workspace)

	return cfg, nil
}

// Save writes the config to disk.
func Save(cfg *Config, path string) error {
	if path == "" {
		path = DefaultConfigPath()
	}
	path = expandHome(path)

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("creating config dir: %w", err)
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}

	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("writing config: %w", err)
	}

	return nil
}

// InitWorkspace creates the workspace directory and default files.
func InitWorkspace(workspace string) error {
	workspace = expandHome(workspace)

	dirs := []string{
		workspace,
		filepath.Join(workspace, "sessions"),
		filepath.Join(workspace, "skills"),
		filepath.Join(workspace, "media"),
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("creating directory %s: %w", dir, err)
		}
	}

	// Create default MEMORY.md if not present
	memFile := filepath.Join(workspace, "MEMORY.md")
	if _, err := os.Stat(memFile); os.IsNotExist(err) {
		content := "# Memory\n\nThis file stores long-term facts and preferences.\n"
		if err := os.WriteFile(memFile, []byte(content), 0644); err != nil {
			return err
		}
	}

	// Create default HEARTBEAT.md if not present
	hbFile := filepath.Join(workspace, "HEARTBEAT.md")
	if _, err := os.Stat(hbFile); os.IsNotExist(err) {
		content := "# Heartbeat Tasks\n\nAdd recurring tasks here as checkboxes:\n\n- [ ] Example: check the weather\n"
		if err := os.WriteFile(hbFile, []byte(content), 0644); err != nil {
			return err
		}
	}

	return nil
}

// ResolveProviderEndpoint returns (apiBase, apiKey) for a given provider name.
func ResolveProviderEndpoint(cfg *Config) (apiBase, apiKey string) {
	name := cfg.Agents.Defaults.Provider

	var creds *ProviderCreds
	switch name {
	case "anthropic":
		creds = cfg.Providers.Anthropic
	case "openai":
		creds = cfg.Providers.OpenAI
	case "openrouter":
		creds = cfg.Providers.OpenRouter
	case "deepseek":
		creds = cfg.Providers.DeepSeek
	case "groq":
		creds = cfg.Providers.Groq
	case "mistral":
		creds = cfg.Providers.Mistral
	case "gemini":
		creds = cfg.Providers.Gemini
	case "moonshot":
		creds = cfg.Providers.Moonshot
	case "siliconflow":
		creds = cfg.Providers.SiliconFlow
	case "ollama":
		creds = cfg.Providers.Ollama
	case "aihubmix":
		creds = cfg.Providers.AiHubMix
	case "custom":
		creds = cfg.Providers.Custom
	}

	if creds != nil {
		if creds.APIBase != "" {
			apiBase = creds.APIBase
		}
		if creds.APIKey != "" {
			apiKey = creds.APIKey
		}
	}

	// Fall back to well-known base URLs
	if apiBase == "" {
		switch name {
		case "anthropic":
			apiBase = "https://api.anthropic.com/v1"
		case "openai":
			apiBase = "https://api.openai.com/v1"
		case "openrouter":
			apiBase = "https://openrouter.ai/api/v1"
		case "deepseek":
			apiBase = "https://api.deepseek.com/v1"
		case "groq":
			apiBase = "https://api.groq.com/openai/v1"
		case "mistral":
			apiBase = "https://api.mistral.ai/v1"
		case "gemini":
			apiBase = "https://generativelanguage.googleapis.com/v1beta/openai"
		case "moonshot":
			apiBase = "https://api.moonshot.cn/v1"
		case "siliconflow":
			apiBase = "https://api.siliconflow.cn/v1"
		case "ollama":
			apiBase = "http://localhost:11434/v1"
		case "aihubmix":
			apiBase = "https://aihubmix.com/v1"
		}
	}

	return apiBase, apiKey
}

func expandHome(path string) string {
	if len(path) >= 2 && path[:2] == "~/" {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, path[2:])
	}
	return path
}
