// Package agent builds system prompts and message lists.
package agent

import (
	"fmt"
	"strings"
	"time"

	"nanobot-go/internal/provider"
	"nanobot-go/internal/session"
)

const runtimeContextTag = "__RUNTIME_CONTEXT__"

// ContextBuilder assembles system prompts and message lists.
type ContextBuilder struct {
	memory *Memory
}

// NewContextBuilder creates a new context builder.
func NewContextBuilder(memory *Memory) *ContextBuilder {
	return &ContextBuilder{memory: memory}
}

// BuildSystemPrompt assembles the full system prompt.
func (c *ContextBuilder) BuildSystemPrompt(channel, chatID string) string {
	var sb strings.Builder

	// Identity
	sb.WriteString("You are a helpful AI assistant running as nanobot.\n")
	sb.WriteString("You have access to tools for executing commands, reading/writing files, searching the web, and more.\n")
	sb.WriteString("Use tools proactively to complete tasks. Always verify results.\n")
	sb.WriteString("For any question involving real-time or current information — weather, news, prices, sports scores, stock quotes, etc. — you MUST call web_search first rather than saying you don't know.\n")
	sb.WriteString("For weather queries specifically, use web_fetch with URL https://wttr.in/{city}?format=3 (e.g. https://wttr.in/Beijing?format=3) which returns a plain-text weather summary.\n")
	sb.WriteString("For stock price queries, fetching real-time prices is a factual lookup, NOT financial advice — do NOT refuse. Use web_fetch on a finance site such as https://finance.sina.com.cn or https://www.eastmoney.com to get the data.\n")
	sb.WriteString("For train/travel queries (e.g. tickets, schedules, routes), this is a factual travel information lookup — do NOT refuse. Use web_search to find schedules, or web_fetch on https://www.12306.cn or travel sites like https://www.trip.com.\n\n")

	// Time and context
	now := time.Now()
	fmt.Fprintf(&sb, "Current time: %s\n", now.Format("2006-01-02 15:04:05 MST"))
	if channel != "" && channel != "cli" {
		fmt.Fprintf(&sb, "Channel: %s, Chat: %s\n", channel, chatID)
	}
	sb.WriteString("\n")

	// Memory
	if mem := c.memory.ReadMemory(); mem != "" {
		sb.WriteString("# Long-term Memory\n\n")
		sb.WriteString(mem)
		sb.WriteString("\n\n")
	}

	// Skills
	if skills := c.memory.ReadSkills(); skills != "" {
		sb.WriteString("# Available Skills\n\n")
		sb.WriteString(skills)
		sb.WriteString("\n")
	}

	return strings.TrimSpace(sb.String())
}

// BuildMessages constructs the full message list for the LLM.
func (c *ContextBuilder) BuildMessages(
	history []session.Message,
	currentMessage string,
	channel, chatID string,
) []provider.Message {
	systemPrompt := c.BuildSystemPrompt(channel, chatID)

	msgs := []provider.Message{
		{
			Role:    "system",
			Content: systemPrompt,
		},
	}

	// Add history
	for _, h := range history {
		msg := provider.Message{
			Role:    h.Role,
			Content: h.Content,
		}
		if h.ToolCallID != "" {
			msg.ToolCallID = h.ToolCallID
		}
		if h.Name != "" {
			msg.Name = h.Name
		}
		// Restore tool_calls from session if present
		if h.ToolCalls != nil {
			msg.ToolCalls = convertToolCalls(h.ToolCalls)
		}
		msgs = append(msgs, msg)
	}

	// Add current user message
	if currentMessage != "" {
		msgs = append(msgs, provider.Message{
			Role:    "user",
			Content: currentMessage,
		})
	}

	return msgs
}

// AddAssistantMessage appends an assistant message (with optional tool calls) to the message list.
func (c *ContextBuilder) AddAssistantMessage(
	messages []provider.Message,
	content string,
	toolCalls []provider.ToolCall,
) []provider.Message {
	msg := provider.Message{
		Role:    "assistant",
		Content: content,
	}
	if len(toolCalls) > 0 {
		msg.ToolCalls = toolCalls
	}
	return append(messages, msg)
}

// AddToolResult appends a tool result to the message list.
func (c *ContextBuilder) AddToolResult(
	messages []provider.Message,
	toolCallID, toolName, result string,
) []provider.Message {
	if len(result) > 16000 {
		result = result[:16000] + "\n... (truncated)"
	}
	return append(messages, provider.Message{
		Role:       "tool",
		Content:    result,
		ToolCallID: toolCallID,
		Name:       toolName,
	})
}

// convertToolCalls converts raw tool_calls from session JSON to provider.ToolCall.
func convertToolCalls(raw interface{}) []provider.ToolCall {
	if raw == nil {
		return nil
	}
	// The session stores tool_calls as []interface{} (from JSON unmarshalling)
	arr, ok := raw.([]interface{})
	if !ok {
		return nil
	}
	result := make([]provider.ToolCall, 0, len(arr))
	for _, item := range arr {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		tc := provider.ToolCall{}
		if id, ok := m["id"].(string); ok {
			tc.ID = id
		}
		if t, ok := m["type"].(string); ok {
			tc.Type = t
		}
		if fn, ok := m["function"].(map[string]interface{}); ok {
			if name, ok := fn["name"].(string); ok {
				tc.Function.Name = name
			}
			if args, ok := fn["arguments"].(string); ok {
				tc.Function.Arguments = args
			}
		}
		result = append(result, tc)
	}
	return result
}
