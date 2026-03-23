// Package agent implements the core agent processing loop.
package agent

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"nanobot-go/internal/bus"
	"nanobot-go/internal/provider"
	"nanobot-go/internal/session"
	"nanobot-go/internal/tools"
)

const maxToolResultChars = 16000

// Loop is the core agent processing engine.
type Loop struct {
	bus           *bus.Bus
	provider      *provider.OpenAIProvider
	workspace     string
	model         string
	maxIterations int
	registry      *tools.Registry
	sessions      *session.Manager
	context       *ContextBuilder
	memory        *Memory
	lastUsage     map[string]int
	startTime     time.Time
	mu            sync.Mutex

	// streaming support
	stream bool
}

// LoopConfig configures the agent loop.
type LoopConfig struct {
	Workspace           string
	Model               string
	MaxTokens           int
	Temperature         float64
	MaxToolIterations   int
	WebSearchProvider   string
	WebSearchAPIKey     string
	WebSearchMaxResults int
	WebProxy            string
	ExecEnabled         bool
	ExecTimeout         int
	ExecPathAppend      string
	RestrictToWorkspace bool
	Stream              bool
}

// NewLoop creates a new agent loop.
func NewLoop(
	b *bus.Bus,
	prov *provider.OpenAIProvider,
	sm *session.Manager,
	cfg LoopConfig,
) *Loop {
	mem := NewMemory(cfg.Workspace)
	ctx := NewContextBuilder(mem)
	registry := tools.NewRegistry()

	loop := &Loop{
		bus:           b,
		provider:      prov,
		workspace:     cfg.Workspace,
		model:         cfg.Model,
		maxIterations: cfg.MaxToolIterations,
		registry:      registry,
		sessions:      sm,
		context:       ctx,
		memory:        mem,
		lastUsage:     make(map[string]int),
		startTime:     time.Now(),
		stream:        cfg.Stream,
	}

	loop.registerTools(cfg)
	return loop
}

func (l *Loop) registerTools(cfg LoopConfig) {
	allowedDir := ""
	if cfg.RestrictToWorkspace {
		allowedDir = cfg.Workspace
	}

	// Filesystem tools
	l.registry.Register(&tools.ReadFileTool{Workspace: cfg.Workspace, AllowedDir: allowedDir})
	l.registry.Register(&tools.WriteFileTool{Workspace: cfg.Workspace, AllowedDir: allowedDir})
	l.registry.Register(&tools.EditFileTool{Workspace: cfg.Workspace, AllowedDir: allowedDir})
	l.registry.Register(&tools.ListDirTool{Workspace: cfg.Workspace, AllowedDir: allowedDir})
	l.registry.Register(&tools.GlobFilesTool{Workspace: cfg.Workspace, AllowedDir: allowedDir})
	l.registry.Register(&tools.GrepFilesTool{Workspace: cfg.Workspace, AllowedDir: allowedDir})

	// Exec tool
	if cfg.ExecEnabled {
		l.registry.Register(&tools.ExecTool{
			WorkingDir:          cfg.Workspace,
			Timeout:             cfg.ExecTimeout,
			RestrictToWorkspace: cfg.RestrictToWorkspace,
			PathAppend:          cfg.ExecPathAppend,
		})
	}

	// Web tools
	maxResults := cfg.WebSearchMaxResults
	if maxResults == 0 {
		maxResults = 5
	}
	l.registry.Register(&tools.WebSearchTool{
		Provider:   cfg.WebSearchProvider,
		APIKey:     cfg.WebSearchAPIKey,
		MaxResults: maxResults,
		Proxy:      cfg.WebProxy,
	})
	l.registry.Register(&tools.WebFetchTool{
		Proxy: cfg.WebProxy,
	})

	// Message tool
	msgTool := tools.NewMessageTool(func(channel, chatID, content string) error {
		l.bus.PublishOutbound(bus.OutboundMessage{
			Channel: channel,
			ChatID:  chatID,
			Content: content,
		})
		return nil
	})
	l.registry.Register(msgTool)

	// Memory tool
	l.registry.Register(&tools.SaveMemoryTool{
		MemoryPath: l.memory.MemoryPath(),
	})
}

// getToolDefinitions converts the registry to provider-compatible tool defs.
func (l *Loop) getToolDefinitions() []provider.Tool {
	defs := l.registry.GetDefinitions()
	result := make([]provider.Tool, len(defs))
	for i, d := range defs {
		result[i] = provider.Tool{
			Type: d.Type,
			Function: provider.FunctionDef{
				Name:        d.Function.Name,
				Description: d.Function.Description,
				Parameters:  d.Function.Parameters,
			},
		}
	}
	return result
}

// Run starts the agent loop, processing messages from the bus.
func (l *Loop) Run() {
	log.Println("Agent loop started")
	for {
		msg, ok := l.bus.ConsumeInbound()
		if !ok {
			return // Bus closed
		}

		go l.dispatch(msg)
	}
}

func (l *Loop) dispatch(msg bus.InboundMessage) {
	cmd := strings.TrimSpace(strings.ToLower(msg.Content))

	switch cmd {
	case "/stop", "/restart", "/status", "/new", "/help":
		resp := l.handleCommand(msg)
		if resp != nil {
			l.bus.PublishOutbound(*resp)
		}
		return
	}

	response, err := l.ProcessMessage(msg, nil)
	if err != nil {
		log.Printf("Error processing message: %v", err)
		l.bus.PublishOutbound(bus.OutboundMessage{
			Channel: msg.Channel,
			ChatID:  msg.ChatID,
			Content: "Sorry, I encountered an error processing your message.",
		})
		return
	}
	if response != nil {
		l.bus.PublishOutbound(*response)
	}
}

func (l *Loop) handleCommand(msg bus.InboundMessage) *bus.OutboundMessage {
	cmd := strings.TrimSpace(strings.ToLower(msg.Content))
	switch cmd {
	case "/new":
		sess := l.sessions.GetOrCreate(msg.SessionKey())
		sess.Clear()
		l.sessions.Save(sess)
		l.sessions.Invalidate(msg.SessionKey())
		return &bus.OutboundMessage{Channel: msg.Channel, ChatID: msg.ChatID, Content: "New session started."}

	case "/status":
		uptime := time.Since(l.startTime).Round(time.Second)
		sess := l.sessions.GetOrCreate(msg.SessionKey())
		msgs := len(sess.GetHistory(0))
		content := fmt.Sprintf("nanobot-go running\nModel: %s\nUptime: %v\nSession messages: %d",
			l.model, uptime, msgs)
		return &bus.OutboundMessage{Channel: msg.Channel, ChatID: msg.ChatID, Content: content}

	case "/help":
		lines := []string{
			"nanobot commands:",
			"/new — Start a new conversation",
			"/stop — Stop the current task",
			"/status — Show bot status",
			"/help — Show available commands",
		}
		return &bus.OutboundMessage{Channel: msg.Channel, ChatID: msg.ChatID, Content: strings.Join(lines, "\n")}

	case "/stop":
		return &bus.OutboundMessage{Channel: msg.Channel, ChatID: msg.ChatID, Content: "No active task to stop."}
	}
	return nil
}

// ProcessMessage processes a single inbound message and returns the response.
func (l *Loop) ProcessMessage(msg bus.InboundMessage, onDelta func(string)) (*bus.OutboundMessage, error) {
	isCron := msg.SenderID == "cron"

	// Cron jobs use a throwaway session so each trigger starts with a clean context.
	var sess *session.Session
	if isCron {
		sess = &session.Session{Key: "cron-ephemeral"}
	} else {
		sess = l.sessions.GetOrCreate(msg.SessionKey())
	}

	// Set tool context
	l.setToolContext(msg.Channel, msg.ChatID)
	if mt := l.registry.Get("message"); mt != nil {
		if msgTool, ok := mt.(*tools.MessageTool); ok {
			msgTool.StartTurn()
		}
	}

	history := sess.GetHistory(0)
	messages := l.context.BuildMessages(history, msg.Content, msg.Channel, msg.ChatID)
	toolDefs := l.getToolDefinitions()

	finalContent, newMessages, usage, err := l.runAgentLoop(messages, toolDefs, onDelta)
	if err != nil {
		return nil, err
	}

	// Update usage stats
	l.mu.Lock()
	l.lastUsage = usage
	l.mu.Unlock()

	// Cron sessions are ephemeral — don't persist.
	if !isCron {
		l.saveTurn(sess, newMessages, 1+len(history))
		if err := l.sessions.Save(sess); err != nil {
			log.Printf("Warning: failed to save session: %v", err)
		}
	}

	// If message tool sent something, don't send final response
	if mt := l.registry.Get("message"); mt != nil {
		if msgTool, ok := mt.(*tools.MessageTool); ok && msgTool.SentInTurn() {
			return nil, nil
		}
	}

	if finalContent == "" {
		finalContent = "I've completed processing but have no response to give."
	}

	return &bus.OutboundMessage{
		Channel: msg.Channel,
		ChatID:  msg.ChatID,
		Content: finalContent,
	}, nil
}

func (l *Loop) runAgentLoop(
	messages []provider.Message,
	toolDefs []provider.Tool,
	onDelta func(string),
) (string, []provider.Message, map[string]int, error) {
	var (
		finalContent string
		usage        = map[string]int{}
	)

	for iteration := 0; iteration < l.maxIterations; iteration++ {
		var (
			resp *provider.AgentResponse
			err  error
		)

		if onDelta != nil && l.stream {
			resp, err = l.provider.ChatStreamWithRetry(messages, toolDefs, onDelta)
		} else {
			resp, err = l.provider.ChatWithRetry(messages, toolDefs)
		}

		if err != nil {
			return "", messages, usage, fmt.Errorf("LLM call failed: %w", err)
		}

		usage["prompt_tokens"] = resp.Usage.PromptTokens
		usage["completion_tokens"] = resp.Usage.CompletionTokens

		if resp.HasToolCalls {
			// Build tool_calls list for the assistant message
			rawToolCalls := make([]provider.ToolCall, len(resp.ToolCalls))
			for i, tc := range resp.ToolCalls {
				argsJSON, _ := json.Marshal(tc.Arguments)
				rawToolCalls[i] = provider.ToolCall{
					ID:   tc.ID,
					Type: "function",
					Function: provider.FunctionCall{
						Name:      tc.Name,
						Arguments: string(argsJSON),
					},
				}
			}
			messages = l.context.AddAssistantMessage(messages, resp.Content, rawToolCalls)

			// Execute each tool call
			for _, tc := range resp.ToolCalls {
				log.Printf("Tool call: %s(%v)", tc.Name, argsPreview(tc.Arguments))
				result, _ := l.registry.Execute(tc.Name, tc.Arguments)
				messages = l.context.AddToolResult(messages, tc.ID, tc.Name, result)
			}
		} else {
			messages = l.context.AddAssistantMessage(messages, resp.Content, nil)
			finalContent = resp.Content
			break
		}
	}

	if finalContent == "" {
		finalContent = fmt.Sprintf("I reached the maximum number of tool iterations (%d) without completing the task.", l.maxIterations)
	}

	return finalContent, messages, usage, nil
}

func (l *Loop) setToolContext(channel, chatID string) {
	for _, name := range []string{"message", "cron"} {
		if t := l.registry.Get(name); t != nil {
			type contextSetter interface {
				SetContext(channel, chatID string)
			}
			if cs, ok := t.(contextSetter); ok {
				cs.SetContext(channel, chatID)
			}
		}
	}
}

func (l *Loop) saveTurn(sess *session.Session, messages []provider.Message, skip int) {
	now := time.Now().Format(time.RFC3339)
	for _, m := range messages[skip:] {
		if m.Role == "assistant" && m.Content == nil && m.ToolCalls == nil {
			continue // Skip empty assistant messages
		}

		entry := session.Message{
			Role:       m.Role,
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
			Name:       m.Name,
			Timestamp:  now,
		}

		if len(m.ToolCalls) > 0 {
			// Convert tool calls to interface{} for JSON serialization
			tcs := make([]interface{}, len(m.ToolCalls))
			for i, tc := range m.ToolCalls {
				tcs[i] = map[string]interface{}{
					"id":   tc.ID,
					"type": tc.Type,
					"function": map[string]interface{}{
						"name":      tc.Function.Name,
						"arguments": tc.Function.Arguments,
					},
				}
			}
			entry.ToolCalls = tcs
		}

		sess.Messages = append(sess.Messages, entry)
	}
	sess.UpdatedAt = time.Now()
}

// CronTool returns the cron tool if registered.
func (l *Loop) CronTool() tools.Tool {
	return l.registry.Get("cron")
}

// SetCronService registers a cron tool with the given service.
func (l *Loop) SetCronService(svc tools.CronService) {
	ct := tools.NewCronTool(svc)
	l.registry.Register(ct)
}

func argsPreview(args map[string]interface{}) string {
	if len(args) == 0 {
		return ""
	}
	// Show first value
	for _, v := range args {
		s := fmt.Sprintf("%v", v)
		if len(s) > 60 {
			s = s[:60] + "..."
		}
		return s
	}
	return ""
}
