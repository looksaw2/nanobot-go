// Package config defines the nanobot configuration schema.
// Compatible with the Python nanobot config.json format.
package config

// Config is the root configuration structure.
type Config struct {
	Providers ProvidersConfig `json:"providers"`
	Agents    AgentsConfig    `json:"agents"`
	Channels  ChannelsConfig  `json:"channels"`
	Tools     ToolsConfig     `json:"tools"`
	Gateway   GatewayConfig   `json:"gateway"`
}

// ProvidersConfig holds API credentials for each provider.
type ProvidersConfig struct {
	Anthropic    *ProviderCreds `json:"anthropic,omitempty"`
	OpenAI       *ProviderCreds `json:"openai,omitempty"`
	OpenRouter   *ProviderCreds `json:"openrouter,omitempty"`
	DeepSeek     *ProviderCreds `json:"deepseek,omitempty"`
	Groq         *ProviderCreds `json:"groq,omitempty"`
	Mistral      *ProviderCreds `json:"mistral,omitempty"`
	Gemini       *ProviderCreds `json:"gemini,omitempty"`
	Moonshot     *ProviderCreds `json:"moonshot,omitempty"`
	SiliconFlow  *ProviderCreds `json:"siliconflow,omitempty"`
	Ollama       *ProviderCreds `json:"ollama,omitempty"`
	AiHubMix     *ProviderCreds `json:"aihubmix,omitempty"`
	Custom       *ProviderCreds `json:"custom,omitempty"`
}

// ProviderCreds holds API key and base URL for a provider.
type ProviderCreds struct {
	APIKey       string            `json:"apiKey,omitempty"`
	APIBase      string            `json:"apiBase,omitempty"`
	ExtraHeaders map[string]string `json:"extraHeaders,omitempty"`
}

// AgentsConfig holds agent settings.
type AgentsConfig struct {
	Defaults AgentDefaults `json:"defaults"`
}

// AgentDefaults holds the default agent configuration.
type AgentDefaults struct {
	Model               string   `json:"model"`
	Provider            string   `json:"provider"`
	Workspace           string   `json:"workspace"`
	MaxTokens           int      `json:"maxTokens"`
	ContextWindowTokens int      `json:"contextWindowTokens"`
	Temperature         float64  `json:"temperature"`
	MaxToolIterations   int      `json:"maxToolIterations"`
	ReasoningEffort     *string  `json:"reasoningEffort,omitempty"`
}

// ChannelsConfig holds configuration for each messaging channel.
type ChannelsConfig struct {
	Telegram  *TelegramChannelConfig  `json:"telegram,omitempty"`
	Discord   *DiscordChannelConfig   `json:"discord,omitempty"`
	Slack     *SlackChannelConfig     `json:"slack,omitempty"`
}

// TelegramChannelConfig is the Telegram bot configuration.
type TelegramChannelConfig struct {
	Enabled     bool    `json:"enabled"`
	Token       string  `json:"token"`
	AllowFrom   []int64 `json:"allowFrom,omitempty"`
	GroupPolicy string  `json:"groupPolicy,omitempty"`
}

// DiscordChannelConfig is the Discord bot configuration.
type DiscordChannelConfig struct {
	Enabled   bool     `json:"enabled"`
	Token     string   `json:"token"`
	AllowFrom []string `json:"allowFrom,omitempty"`
}

// SlackChannelConfig is the Slack bot configuration.
type SlackChannelConfig struct {
	Enabled     bool   `json:"enabled"`
	BotToken    string `json:"botToken"`
	AppToken    string `json:"appToken"`
	AllowFrom   []string `json:"allowFrom,omitempty"`
}

// ToolsConfig holds tool configuration.
type ToolsConfig struct {
	Web                 WebToolConfig  `json:"web"`
	Exec                ExecToolConfig `json:"exec"`
	RestrictToWorkspace bool           `json:"restrictToWorkspace"`
	MCPServers          map[string]MCPServerConfig `json:"mcpServers,omitempty"`
}

// WebToolConfig holds web tool configuration.
type WebToolConfig struct {
	Search WebSearchConfig `json:"search"`
	Proxy  *string         `json:"proxy,omitempty"`
}

// WebSearchConfig holds web search configuration.
type WebSearchConfig struct {
	Provider   string `json:"provider"`
	APIKey     string `json:"apiKey,omitempty"`
	MaxResults int    `json:"maxResults"`
}

// ExecToolConfig holds exec tool configuration.
type ExecToolConfig struct {
	Enable     bool   `json:"enable"`
	Timeout    int    `json:"timeout"`
	PathAppend string `json:"pathAppend,omitempty"`
}

// MCPServerConfig holds MCP server configuration.
type MCPServerConfig struct {
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

// GatewayConfig holds gateway server configuration.
type GatewayConfig struct {
	Host      string          `json:"host"`
	Port      int             `json:"port"`
	Heartbeat HeartbeatConfig `json:"heartbeat"`
}

// HeartbeatConfig holds heartbeat configuration.
type HeartbeatConfig struct {
	Enabled   bool `json:"enabled"`
	IntervalS int  `json:"intervalS"`
}

// DefaultConfig returns a configuration with sensible defaults.
func DefaultConfig() *Config {
	workspace := "~/.nanobot/workspace"
	return &Config{
		Agents: AgentsConfig{
			Defaults: AgentDefaults{
				Model:               "anthropic/claude-opus-4-5",
				Provider:            "openrouter",
				Workspace:           workspace,
				MaxTokens:           8192,
				ContextWindowTokens: 65536,
				Temperature:         0.1,
				MaxToolIterations:   40,
			},
		},
		Tools: ToolsConfig{
			Web: WebToolConfig{
				Search: WebSearchConfig{
					Provider:   "bing",
					MaxResults: 5,
				},
			},
			Exec: ExecToolConfig{
				Enable:  true,
				Timeout: 60,
			},
		},
		Gateway: GatewayConfig{
			Host: "0.0.0.0",
			Port: 18790,
			Heartbeat: HeartbeatConfig{
				Enabled:   true,
				IntervalS: 1800,
			},
		},
	}
}
