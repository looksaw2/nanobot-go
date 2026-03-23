// nanobot-go: A Go implementation of the nanobot personal AI assistant.
package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"nanobot-go/internal/agent"
	"nanobot-go/internal/bus"
	"nanobot-go/internal/channels"
	"nanobot-go/internal/config"
	"nanobot-go/internal/cron"
	"nanobot-go/internal/provider"
	"nanobot-go/internal/session"
)

const version = "0.1.0"

var (
	configPath    string
	workspacePath string
	verbose       bool
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "nanobot",
		Short: "nanobot-go: A lightweight personal AI assistant",
		Long: `nanobot-go is a Go implementation of the nanobot personal AI assistant.
		It supports CLI chat, Telegram, and more messaging channels.
		Configuration is stored in ~/.nanobot/config.json (compatible with Python nanobot).`,
		Version: version,
		// 直接运行（双击或不带子命令）时自动检测并启动
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAutoStart()
		},
	}

	rootCmd.PersistentFlags().StringVar(&configPath, "config", "", "Config file path (default: ~/.nanobot/config.json)")
	rootCmd.PersistentFlags().StringVar(&workspacePath, "workspace", "", "Workspace directory (default: ~/.nanobot/workspace)")
	rootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false, "Enable verbose logging")

	rootCmd.AddCommand(agentCmd(), gatewayCmd(), onboardCmd(), statusCmd())

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

// agentCmd is the interactive CLI agent command.
func agentCmd() *cobra.Command {
	var message string
	var stream bool
	var noMarkdown bool

	cmd := &cobra.Command{
		Use:   "agent",
		Short: "Chat with the AI agent interactively",
		Long:  `Start an interactive chat session with the AI agent in the terminal.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, workspace, err := loadConfig()
			if err != nil {
				return err
			}

			prov, err := buildProvider(cfg)
			if err != nil {
				return err
			}

			sm := session.NewManager(workspace)
			b := bus.NewBus(100)

			loopCfg := buildLoopConfig(cfg, workspace, stream)
			loop := agent.NewLoop(b, prov, sm, loopCfg)
			loop.SetCronService(cron.NewService(b))

			if message != "" {
				// Single message mode
				msg := bus.InboundMessage{
					Channel:  "cli",
					ChatID:   "direct",
					SenderID: "user",
					Content:  message,
				}
				resp, err := loop.ProcessMessage(msg, nil)
				if err != nil {
					return err
				}
				if resp != nil && resp.Content != "" {
					if !noMarkdown {
						fmt.Println(resp.Content)
					} else {
						fmt.Println(resp.Content)
					}
				}
				return nil
			}

			// Interactive mode
			printBanner()
			return runInteractive(loop, b, stream)
		},
	}

	cmd.Flags().StringVarP(&message, "message", "m", "", "Single message to send (non-interactive)")
	cmd.Flags().BoolVar(&stream, "stream", true, "Enable streaming output")
	cmd.Flags().BoolVar(&noMarkdown, "no-markdown", false, "Disable markdown rendering")
	return cmd
}

// gatewayCmd starts the multi-channel gateway server.
func gatewayCmd() *cobra.Command {
	var port int

	cmd := &cobra.Command{
		Use:   "gateway",
		Short: "Start the multi-channel gateway server",
		Long:  `Start the gateway server connecting all enabled channels (Telegram, Discord, etc.) to the AI agent.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, workspace, err := loadConfig()
			if err != nil {
				return err
			}

			if port > 0 {
				cfg.Gateway.Port = port
			}

			prov, err := buildProvider(cfg)
			if err != nil {
				return err
			}

			sm := session.NewManager(workspace)
			b := bus.NewBus(100)

			// Build agent loop
			loopCfg := buildLoopConfig(cfg, workspace, false)
			loop := agent.NewLoop(b, prov, sm, loopCfg)

			// Build channel manager
			chanMgr := channels.NewManager(b)

			// Register Telegram if configured
			if cfg.Channels.Telegram != nil && cfg.Channels.Telegram.Enabled {
				tgCfg := cfg.Channels.Telegram
				if tgCfg.Token == "" {
					log.Println("Warning: Telegram enabled but no token configured")
				} else {
					tgChan, err := channels.NewTelegramChannel(tgCfg.Token, tgCfg.AllowFrom)
					if err != nil {
						log.Printf("Warning: failed to init Telegram: %v", err)
					} else {
						chanMgr.Register(tgChan)
					}
				}
			}

			// Register cron service
			cronSvc := cron.NewService(b)
			loop.SetCronService(cronSvc)

			// Start the agent loop
			go loop.Run()

			// Start channels
			chanMgr.StartAll()

			printBanner()
			fmt.Printf("Gateway started (port %d). Press Ctrl+C to stop.\n", cfg.Gateway.Port)

			// Handle outbound messages from bus (route to channels)
			go routeOutbound(b, chanMgr)

			// Wait for shutdown signal
			quit := make(chan os.Signal, 1)
			signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
			<-quit

			fmt.Println("\nShutting down...")
			chanMgr.StopAll()
			return nil
		},
	}

	cmd.Flags().IntVar(&port, "port", 0, "Override gateway port")
	return cmd
}

// onboardCmd initializes the config and workspace.
func onboardCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "onboard",
		Short: "Initialize nanobot configuration and workspace",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgPath := configPath
			if cfgPath == "" {
				cfgPath = config.DefaultConfigPath()
			}

			workspace := workspacePath
			if workspace == "" {
				workspace = config.DefaultWorkspacePath()
			}

			// Check if config already exists
			if _, err := os.Stat(cfgPath); err == nil {
				fmt.Printf("Config already exists at %s\n", cfgPath)
				fmt.Print("Overwrite? [y/N] ")
				var answer string
				fmt.Scanln(&answer)
				if strings.ToLower(answer) != "y" {
					fmt.Println("Keeping existing config.")
					return nil
				}
			}

			// Interactive setup
			cfg := config.DefaultConfig()
			cfg.Agents.Defaults.Workspace = workspace

			fmt.Println("nanobot-go onboarding")
			fmt.Println("--------------------")

			// Provider selection
			fmt.Println("\nAvailable providers:")
			providers := []struct{ name, desc string }{
				{"openrouter", "OpenRouter (recommended gateway, 200+ models)"},
				{"anthropic", "Anthropic (Claude models)"},
				{"openai", "OpenAI (GPT models)"},
				{"deepseek", "DeepSeek"},
				{"groq", "Groq (fast inference)"},
				{"mistral", "Mistral AI"},
				{"ollama", "Ollama (local models)"},
				{"custom", "Custom OpenAI-compatible endpoint"},
			}
			for i, p := range providers {
				fmt.Printf("  %d. %s - %s\n", i+1, p.name, p.desc)
			}

			fmt.Print("\nProvider name (or number): ")
			scanner := bufio.NewScanner(os.Stdin)
			scanner.Scan()
			provInput := strings.TrimSpace(scanner.Text())

			provName := provInput
			if n := parseInt(provInput); n >= 1 && n <= len(providers) {
				provName = providers[n-1].name
			}
			cfg.Agents.Defaults.Provider = provName

			// API key
			if provName != "ollama" {
				fmt.Printf("API key for %s: ", provName)
				scanner.Scan()
				apiKey := strings.TrimSpace(scanner.Text())
				if apiKey != "" {
					setCreds(cfg, provName, apiKey, "")
				}
			}

			// Model
			defaultModel := defaultModelForProvider(provName)
			fmt.Printf("Model [%s]: ", defaultModel)
			scanner.Scan()
			model := strings.TrimSpace(scanner.Text())
			if model == "" {
				model = defaultModel
			}
			cfg.Agents.Defaults.Model = model

			// Telegram (optional)
			fmt.Print("\nTelegram bot token (optional, press Enter to skip): ")
			scanner.Scan()
			tgToken := strings.TrimSpace(scanner.Text())
			if tgToken != "" {
				cfg.Channels.Telegram = &config.TelegramChannelConfig{
					Enabled: true,
					Token:   tgToken,
				}
				fmt.Print("Your Telegram user ID (for allow-list, optional): ")
				scanner.Scan()
				tgUserID := strings.TrimSpace(scanner.Text())
				if tgUserID != "" {
					if id := parseInt64(tgUserID); id > 0 {
						cfg.Channels.Telegram.AllowFrom = []int64{id}
					}
				}
			}

			// Initialize workspace
			if err := config.InitWorkspace(workspace); err != nil {
				return fmt.Errorf("initializing workspace: %w", err)
			}

			// Save config
			if err := config.Save(cfg, cfgPath); err != nil {
				return fmt.Errorf("saving config: %w", err)
			}

			fmt.Printf("\nConfig saved to: %s\n", cfgPath)
			fmt.Printf("Workspace: %s\n", workspace)
			fmt.Println("\nRun 'nanobot agent' to start chatting!")
			return nil
		},
	}
}

// statusCmd shows the current configuration status.
func statusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show configuration and status",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, workspace, err := loadConfig()
			if err != nil {
				return err
			}

			fmt.Printf("nanobot-go v%s\n\n", version)
			fmt.Printf("Config: %s\n", resolveConfigPath())
			fmt.Printf("Workspace: %s\n\n", workspace)

			defaults := cfg.Agents.Defaults
			fmt.Printf("Model:    %s\n", defaults.Model)
			fmt.Printf("Provider: %s\n", defaults.Provider)
			fmt.Printf("Max tokens: %d\n", defaults.MaxTokens)
			fmt.Printf("Max iterations: %d\n", defaults.MaxToolIterations)

			fmt.Println("\nChannels:")
			if tg := cfg.Channels.Telegram; tg != nil && tg.Enabled {
				fmt.Println("  telegram: enabled")
			} else {
				fmt.Println("  telegram: disabled")
			}

			fmt.Println("\nTools:")
			fmt.Printf("  exec: %v\n", cfg.Tools.Exec.Enable)
			fmt.Printf("  web search: %s\n", cfg.Tools.Web.Search.Provider)
			if len(cfg.Tools.MCPServers) > 0 {
				fmt.Printf("  MCP servers: %d\n", len(cfg.Tools.MCPServers))
			}

			// Check workspace files
			fmt.Println("\nWorkspace files:")
			for _, f := range []string{"MEMORY.md", "HISTORY.md", "HEARTBEAT.md"} {
				path := workspace + "/" + f
				if info, err := os.Stat(path); err == nil {
					fmt.Printf("  %s (%d bytes)\n", f, info.Size())
				} else {
					fmt.Printf("  %s (not found)\n", f)
				}
			}

			// Count sessions
			sessDir := workspace + "/sessions"
			if entries, err := os.ReadDir(sessDir); err == nil {
				fmt.Printf("\nSessions: %d\n", len(entries))
			}

			return nil
		},
	}
}

// runInteractive runs an interactive CLI session.
func runInteractive(loop *agent.Loop, b *bus.Bus, stream bool) error {
	sessionKey := "cli:direct"

	// Handle outbound in background
	go func() {
		for msg := range b.OutboundChan() {
			if msg.Channel != "cli" {
				continue
			}
			if msg.StreamDelta {
				fmt.Print(msg.Content)
				continue
			}
			if msg.StreamEnd {
				fmt.Println()
				continue
			}
			if msg.Content != "" {
				fmt.Printf("\n\033[1;32mAssistant:\033[0m %s\n", msg.Content)
			}
		}
	}()

	scanner := bufio.NewScanner(os.Stdin)
	_ = sessionKey

	for {
		fmt.Print("\n\033[1;36m>\033[0m ")
		if !scanner.Scan() {
			break
		}
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}
		if isExitCmd(input) {
			fmt.Println("Goodbye!")
			break
		}

		msg := bus.InboundMessage{
			Channel:  "cli",
			ChatID:   "direct",
			SenderID: "user",
			Content:  input,
		}

		var onDelta func(string)
		if stream {
			fmt.Print("\n\033[1;32mAssistant:\033[0m ")
			onDelta = func(delta string) {
				fmt.Print(delta)
			}
		}

		resp, err := loop.ProcessMessage(msg, onDelta)
		if err != nil {
			fmt.Printf("Error: %v\n", err)
			continue
		}
		if stream {
			fmt.Println()
		} else if resp != nil && resp.Content != "" {
			fmt.Printf("\n\033[1;32mAssistant:\033[0m %s\n", resp.Content)
		}
	}

	return nil
}

func routeOutbound(b *bus.Bus, mgr *channels.Manager) {
	for msg := range b.OutboundChan() {
		if err := mgr.Send(msg.Channel, msg.ChatID, msg.Content); err != nil {
			log.Printf("Error routing outbound message: %v", err)
		}
	}
}

func loadConfig() (*config.Config, string, error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, "", err
	}

	workspace := workspacePath
	if workspace == "" {
		workspace = cfg.Agents.Defaults.Workspace
	}
	if workspace == "" {
		workspace = config.DefaultWorkspacePath()
	}

	return cfg, workspace, nil
}

func buildProvider(cfg *config.Config) (*provider.OpenAIProvider, error) {
	apiBase, apiKey := config.ResolveProviderEndpoint(cfg)
	if apiBase == "" {
		return nil, fmt.Errorf("no API base URL found for provider %q — check your config", cfg.Agents.Defaults.Provider)
	}

	d := cfg.Agents.Defaults
	prov := provider.NewOpenAIProvider(apiBase, apiKey, d.Model, d.MaxTokens, d.Temperature)

	if cfg.Tools.Web.Proxy != nil && *cfg.Tools.Web.Proxy != "" {
		if err := prov.SetProxy(*cfg.Tools.Web.Proxy); err != nil {
			log.Printf("Warning: invalid proxy URL: %v", err)
		}
	}

	return prov, nil
}

func buildLoopConfig(cfg *config.Config, workspace string, stream bool) agent.LoopConfig {
	d := cfg.Agents.Defaults
	proxy := ""
	if cfg.Tools.Web.Proxy != nil {
		proxy = *cfg.Tools.Web.Proxy
	}
	return agent.LoopConfig{
		Workspace:           workspace,
		Model:               d.Model,
		MaxTokens:           d.MaxTokens,
		Temperature:         d.Temperature,
		MaxToolIterations:   d.MaxToolIterations,
		WebSearchProvider:   cfg.Tools.Web.Search.Provider,
		WebSearchAPIKey:     cfg.Tools.Web.Search.APIKey,
		WebSearchMaxResults: cfg.Tools.Web.Search.MaxResults,
		WebProxy:            proxy,
		ExecEnabled:         cfg.Tools.Exec.Enable,
		ExecTimeout:         cfg.Tools.Exec.Timeout,
		ExecPathAppend:      cfg.Tools.Exec.PathAppend,
		RestrictToWorkspace: cfg.Tools.RestrictToWorkspace,
		Stream:              stream,
	}
}

func resolveConfigPath() string {
	if configPath != "" {
		return configPath
	}
	return config.DefaultConfigPath()
}

// runAutoStart 是开箱即用入口：检测配置，首次运行引导，然后启动 agent。
func runAutoStart() error {
	cfgPath := configPath
	if cfgPath == "" {
		cfgPath = config.DefaultConfigPath()
	}
	workspace := workspacePath
	if workspace == "" {
		workspace = config.DefaultWorkspacePath()
	}

	printBanner()

	// 检测配置是否存在且有效
	needSetup := true
	if cfg, err := config.Load(cfgPath); err == nil {
		_, apiKey := config.ResolveProviderEndpoint(cfg)
		if apiKey != "" {
			needSetup = false
		}
	}

	if needSetup {
		cfg, err := runSimpleSetup(cfgPath, workspace)
		if err != nil {
			return err
		}
		return startAgent(cfg, workspace, true)
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	if cfg.Agents.Defaults.Workspace != "" && workspacePath == "" {
		workspace = cfg.Agents.Defaults.Workspace
	}
	return startAgent(cfg, workspace, true)
}

// runSimpleSetup 引导小白完成最简配置：选模型 + 输入 token。
func runSimpleSetup(cfgPath, workspace string) (*config.Config, error) {
	fmt.Println("欢迎使用 nanobot！首次使用需要简单配置。")
	fmt.Println()

	scanner := bufio.NewScanner(os.Stdin)

	// 选择模型
	fmt.Println("请选择 AI 模型：")
	fmt.Println("  1. OpenAI  (GPT-4o，需要 OpenAI API Key)")
	fmt.Println("  2. Kimi    (月之暗面 moonshot-v1-8k，需要 Moonshot API Key)")
	fmt.Println()
	fmt.Print("请输入选项 (1 或 2): ")

	scanner.Scan()
	choice := strings.TrimSpace(scanner.Text())

	var provName, model, tokenHint string
	switch choice {
	case "2":
		provName = "moonshot"
		model = "moonshot-v1-8k"
		tokenHint = "Kimi API Key（从 https://platform.moonshot.cn 获取，格式 sk-...）"
	default:
		provName = "openai"
		model = "gpt-4o"
		tokenHint = "OpenAI API Key（从 https://platform.openai.com 获取，格式 sk-...）"
	}

	// 输入 token
	fmt.Println()
	fmt.Printf("请输入 %s: ", tokenHint)
	scanner.Scan()
	apiKey := strings.TrimSpace(scanner.Text())
	if apiKey == "" {
		return nil, fmt.Errorf("API Key 不能为空")
	}

	// 构建配置
	cfg := config.DefaultConfig()
	cfg.Agents.Defaults.Provider = provName
	cfg.Agents.Defaults.Model = model
	cfg.Agents.Defaults.Workspace = workspace
	setCreds(cfg, provName, apiKey, "")

	// 保存
	if err := config.InitWorkspace(workspace); err != nil {
		return nil, fmt.Errorf("初始化工作区失败: %w", err)
	}
	if err := config.Save(cfg, cfgPath); err != nil {
		return nil, fmt.Errorf("保存配置失败: %w", err)
	}

	fmt.Println()
	fmt.Printf("配置已保存到 %s\n", cfgPath)
	fmt.Println("正在启动...")
	fmt.Println()

	return cfg, nil
}

// startAgent 启动交互式 agent（从 agentCmd 拆出，便于复用）。
func startAgent(cfg *config.Config, workspace string, stream bool) error {
	prov, err := buildProvider(cfg)
	if err != nil {
		return err
	}

	sm := session.NewManager(workspace)
	b := bus.NewBus(100)
	loopCfg := buildLoopConfig(cfg, workspace, stream)
	loop := agent.NewLoop(b, prov, sm, loopCfg)
	loop.SetCronService(cron.NewService(b))
	return runInteractive(loop, b, stream)
}

func printBanner() {
	fmt.Println("\033[1;35m")
	fmt.Println(`  _ __   __ _ _ __   ___ | |__   ___ | |_  __ _  ___`)
	fmt.Println(` | '_ \ / _' | '_ \ / _ \| '_ \ / _ \| __|/ _' |/ _ \`)
	fmt.Println(` | | | | (_| | | | | (_) | |_) | (_) | |_| (_| | (_) |`)
	fmt.Println(` |_| |_|\__,_|_| |_|\___/|_.__/ \___/ \__|\__, |\___/`)
	fmt.Printf(`                                             |___/  go v%s`+"\033[0m\n\n", version)
}

func isExitCmd(s string) bool {
	lower := strings.ToLower(s)
	for _, cmd := range []string{"exit", "quit", "/exit", "/quit", ":q"} {
		if lower == cmd {
			return true
		}
	}
	return false
}

func parseInt(s string) int {
	n := 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		} else {
			return 0
		}
	}
	return n
}

func parseInt64(s string) int64 {
	n := int64(0)
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int64(c-'0')
		} else {
			return 0
		}
	}
	return n
}

func setCreds(cfg *config.Config, provider, apiKey, apiBase string) {
	creds := &config.ProviderCreds{APIKey: apiKey, APIBase: apiBase}
	switch provider {
	case "anthropic":
		cfg.Providers.Anthropic = creds
	case "openai":
		cfg.Providers.OpenAI = creds
	case "openrouter":
		cfg.Providers.OpenRouter = creds
	case "deepseek":
		cfg.Providers.DeepSeek = creds
	case "groq":
		cfg.Providers.Groq = creds
	case "mistral":
		cfg.Providers.Mistral = creds
	case "moonshot":
		cfg.Providers.Moonshot = creds
	case "siliconflow":
		cfg.Providers.SiliconFlow = creds
	case "ollama":
		cfg.Providers.Ollama = creds
	case "custom":
		cfg.Providers.Custom = creds
	}
}

func defaultModelForProvider(name string) string {
	defaults := map[string]string{
		"openrouter":  "anthropic/claude-opus-4-5",
		"anthropic":   "claude-opus-4-5-20251101",
		"openai":      "gpt-4o",
		"deepseek":    "deepseek-chat",
		"groq":        "llama-3.3-70b-versatile",
		"mistral":     "mistral-large-latest",
		"gemini":      "gemini-2.0-flash",
		"moonshot":    "moonshot-v1-8k",
		"siliconflow": "deepseek-ai/DeepSeek-V3",
		"ollama":      "llama3.2",
	}
	if d, ok := defaults[name]; ok {
		return d
	}
	return "gpt-4o"
}

