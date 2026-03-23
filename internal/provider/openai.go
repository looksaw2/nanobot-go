// Package provider implements an OpenAI-compatible LLM provider.
package provider

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// OpenAIProvider is an OpenAI-compatible HTTP provider.
type OpenAIProvider struct {
	APIBase      string
	APIKey       string
	Model        string
	MaxTokens    int
	Temperature  float64
	ExtraHeaders map[string]string
	HTTPClient   *http.Client
}

// NewOpenAIProvider creates a new OpenAI-compatible provider.
func NewOpenAIProvider(apiBase, apiKey, model string, maxTokens int, temperature float64) *OpenAIProvider {
	return &OpenAIProvider{
		APIBase:     strings.TrimRight(apiBase, "/"),
		APIKey:      apiKey,
		Model:       model,
		MaxTokens:   maxTokens,
		Temperature: temperature,
		HTTPClient: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

// SetProxy configures an HTTP proxy.
func (p *OpenAIProvider) SetProxy(proxyURL string) error {
	u, err := url.Parse(proxyURL)
	if err != nil {
		return err
	}
	transport := &http.Transport{Proxy: http.ProxyURL(u)}
	p.HTTPClient = &http.Client{
		Transport: transport,
		Timeout:   120 * time.Second,
	}
	return nil
}

// Chat sends a non-streaming chat request and returns the response.
func (p *OpenAIProvider) Chat(messages []Message, tools []Tool) (*AgentResponse, error) {
	req := ChatRequest{
		Model:       p.Model,
		Messages:    messages,
		MaxTokens:   p.MaxTokens,
		Temperature: p.Temperature,
	}
	if len(tools) > 0 {
		req.Tools = tools
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshaling request: %w", err)
	}

	httpReq, err := p.newRequest("POST", "/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	resp, err := p.HTTPClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("HTTP request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(respBody))
	}

	var chatResp ChatResponse
	if err := json.Unmarshal(respBody, &chatResp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	if len(chatResp.Choices) == 0 {
		return nil, fmt.Errorf("empty response from API")
	}

	choice := chatResp.Choices[0]
	result := &AgentResponse{
		Content:      stringContent(choice.Message.Content),
		FinishReason: choice.FinishReason,
		Usage:        chatResp.Usage,
	}

	if len(choice.Message.ToolCalls) > 0 {
		result.HasToolCalls = true
		result.ToolCalls = ParseToolCalls(choice.Message.ToolCalls)
	}

	return result, nil
}

// ChatStream sends a streaming chat request.
// onDelta is called for each content delta.
// Returns the final AgentResponse.
func (p *OpenAIProvider) ChatStream(messages []Message, tools []Tool, onDelta func(string)) (*AgentResponse, error) {
	req := ChatRequest{
		Model:       p.Model,
		Messages:    messages,
		MaxTokens:   p.MaxTokens,
		Temperature: p.Temperature,
		Stream:      true,
	}
	if len(tools) > 0 {
		req.Tools = tools
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshaling request: %w", err)
	}

	httpReq, err := p.newRequest("POST", "/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	resp, err := p.HTTPClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("HTTP request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	// Accumulate streaming state
	var (
		contentBuilder strings.Builder
		allToolCalls   []ToolCall                    // indexed by tool_call index
		tcArgs         = make(map[int]*strings.Builder)
		finishReason   string
		usage          Usage
	)

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}

		var chunk StreamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			log.Printf("warning: failed to parse stream chunk: %v", err)
			continue
		}

		if chunk.Usage != nil {
			usage = *chunk.Usage
		}

		for _, choice := range chunk.Choices {
			if choice.FinishReason != "" {
				finishReason = choice.FinishReason
			}

			// Content delta
			if choice.Delta.Content != "" {
				contentBuilder.WriteString(choice.Delta.Content)
				if onDelta != nil {
					onDelta(choice.Delta.Content)
				}
			}

			// Tool call deltas
			for _, tc := range choice.Delta.ToolCalls {
				idx := 0
				// The index field in the delta tells us which tool call this belongs to.
				// We use the tool call's ID to track it if present.
				if tc.ID != "" {
					// New tool call starting
					for len(allToolCalls) <= idx {
						allToolCalls = append(allToolCalls, ToolCall{})
					}
					allToolCalls[idx] = ToolCall{
						ID:   tc.ID,
						Type: tc.Type,
						Function: FunctionCall{
							Name:      tc.Function.Name,
							Arguments: "",
						},
					}
					tcArgs[idx] = &strings.Builder{}
				}
				// Append arguments fragment
				if tc.Function.Arguments != "" && len(tcArgs) > 0 {
					// Find the right accumulator — use last known idx
					for k := range tcArgs {
						if allToolCalls[k].Function.Name == tc.Function.Name || allToolCalls[k].ID == tc.ID {
							idx = k
							break
						}
					}
					if b, ok := tcArgs[idx]; ok {
						b.WriteString(tc.Function.Arguments)
					}
				}
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading stream: %w", err)
	}

	// Finalize tool call arguments
	for i, tc := range allToolCalls {
		if b, ok := tcArgs[i]; ok {
			allToolCalls[i] = ToolCall{
				ID:   tc.ID,
				Type: tc.Type,
				Function: FunctionCall{
					Name:      tc.Function.Name,
					Arguments: b.String(),
				},
			}
		}
	}

	result := &AgentResponse{
		Content:      contentBuilder.String(),
		FinishReason: finishReason,
		Usage:        usage,
	}

	if len(allToolCalls) > 0 {
		result.HasToolCalls = true
		result.ToolCalls = ParseToolCalls(allToolCalls)
	}

	return result, nil
}

// ChatWithRetry calls Chat with exponential backoff on transient errors.
func (p *OpenAIProvider) ChatWithRetry(messages []Message, tools []Tool) (*AgentResponse, error) {
	backoff := []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second}
	var lastErr error
	for _, wait := range append([]time.Duration{0}, backoff...) {
		if wait > 0 {
			time.Sleep(wait)
		}
		resp, err := p.Chat(messages, tools)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if !isRetryable(err) {
			break
		}
		log.Printf("Retrying after error: %v", err)
	}
	return nil, lastErr
}

// ChatStreamWithRetry calls ChatStream with exponential backoff.
func (p *OpenAIProvider) ChatStreamWithRetry(messages []Message, tools []Tool, onDelta func(string)) (*AgentResponse, error) {
	backoff := []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second}
	var lastErr error
	for _, wait := range append([]time.Duration{0}, backoff...) {
		if wait > 0 {
			time.Sleep(wait)
		}
		resp, err := p.ChatStream(messages, tools, onDelta)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if !isRetryable(err) {
			break
		}
		log.Printf("Retrying after error: %v", err)
	}
	return nil, lastErr
}

func (p *OpenAIProvider) newRequest(method, path string, body io.Reader) (*http.Request, error) {
	u := p.APIBase + path
	req, err := http.NewRequest(method, u, body)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if p.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.APIKey)
	}
	for k, v := range p.ExtraHeaders {
		req.Header.Set(k, v)
	}

	return req, nil
}

func isRetryable(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "429") ||
		strings.Contains(s, "500") ||
		strings.Contains(s, "502") ||
		strings.Contains(s, "503") ||
		strings.Contains(s, "504") ||
		strings.Contains(s, "timeout") ||
		strings.Contains(s, "connection")
}

// stringContent extracts a string from Message.Content (which can be string or []ContentPart).
func stringContent(content interface{}) string {
	if content == nil {
		return ""
	}
	switch v := content.(type) {
	case string:
		return v
	case []interface{}:
		var sb strings.Builder
		for _, part := range v {
			if m, ok := part.(map[string]interface{}); ok {
				if t, ok := m["text"].(string); ok {
					sb.WriteString(t)
				}
			}
		}
		return sb.String()
	}
	return ""
}
