// Package tools provides built-in tool implementations.
package tools

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// WebSearchTool searches the web using DuckDuckGo HTML or Brave API.
type WebSearchTool struct {
	Provider   string // "ddg" or "brave"
	APIKey     string // for Brave
	MaxResults int
	Proxy      string
	client     *http.Client
}

func (t *WebSearchTool) getClient() *http.Client {
	if t.client != nil {
		return t.client
	}
	transport := &http.Transport{}
	if t.Proxy != "" {
		if u, err := url.Parse(t.Proxy); err == nil {
			transport.Proxy = http.ProxyURL(u)
		}
	}
	t.client = &http.Client{
		Transport: transport,
		Timeout:   30 * time.Second,
	}
	return t.client
}

func (t *WebSearchTool) Name() string { return "web_search" }

func (t *WebSearchTool) Description() string {
	return "Search the web for information. Returns a list of search results with titles, URLs, and snippets."
}

func (t *WebSearchTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"query": map[string]interface{}{
				"type":        "string",
				"description": "The search query.",
			},
			"max_results": map[string]interface{}{
				"type":        "integer",
				"description": fmt.Sprintf("Maximum number of results (default: %d).", t.MaxResults),
			},
		},
		"required": []string{"query"},
	}
}

func (t *WebSearchTool) Execute(args map[string]interface{}) (string, error) {
	query, _ := args["query"].(string)
	if query == "" {
		return "", fmt.Errorf("query is required")
	}

	maxResults := t.MaxResults
	if v, ok := args["max_results"].(float64); ok && v > 0 {
		maxResults = int(v)
	}
	if maxResults <= 0 {
		maxResults = 5
	}

	if t.Provider == "brave" && t.APIKey != "" {
		return t.searchBrave(query, maxResults)
	}
	if t.Provider == "bing" {
		return t.searchBing(query, maxResults)
	}
	return t.searchDDG(query, maxResults)
}

func (t *WebSearchTool) searchBrave(query string, maxResults int) (string, error) {
	reqURL := "https://api.search.brave.com/res/v1/web/search?q=" + url.QueryEscape(query) +
		fmt.Sprintf("&count=%d", maxResults)

	req, _ := http.NewRequest("GET", reqURL, nil)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Subscription-Token", t.APIKey)

	resp, err := t.getClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("brave search request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("brave API error %d: %s", resp.StatusCode, string(body))
	}

	// Parse Brave response (simplified)
	// Full JSON parsing would be more robust
	return fmt.Sprintf("Search results for: %s\n\n%s", query, string(body[:min(len(body), 4000)])), nil
}

func (t *WebSearchTool) searchDDG(query string, maxResults int) (string, error) {
	// Use DuckDuckGo HTML search
	reqURL := "https://html.duckduckgo.com/html/?q=" + url.QueryEscape(query)

	req, _ := http.NewRequest("GET", reqURL, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; nanobot/1.0)")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := t.getClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("search request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	// Parse results from HTML (simplified extraction)
	results := parseHTMLSearchResults(string(body), maxResults)
	if len(results) == 0 {
		return fmt.Sprintf("No results found for: %s", query), nil
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "Search results for: %s\n\n", query)
	for i, r := range results {
		fmt.Fprintf(&sb, "%d. **%s**\n   URL: %s\n   %s\n\n", i+1, r.title, r.url, r.snippet)
	}
	return sb.String(), nil
}

func (t *WebSearchTool) searchBing(query string, maxResults int) (string, error) {
	reqURL := "https://www.bing.com/search?q=" + url.QueryEscape(query) +
		fmt.Sprintf("&count=%d", maxResults)

	req, _ := http.NewRequest("GET", reqURL, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	resp, err := t.getClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("bing search request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	results := parseBingHTMLResults(string(body), maxResults)
	if len(results) == 0 {
		return fmt.Sprintf("No results found for: %s", query), nil
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "Search results for: %s\n\n", query)
	for i, r := range results {
		fmt.Fprintf(&sb, "%d. **%s**\n   URL: %s\n   %s\n\n", i+1, r.title, r.url, r.snippet)
	}
	return sb.String(), nil
}

func parseBingHTMLResults(html string, maxResults int) []searchResult {
	var results []searchResult

	// Bing results are in <li class="b_algo"> blocks
	parts := strings.Split(html, `class="b_algo"`)
	for i := 1; i < len(parts) && len(results) < maxResults; i++ {
		block := parts[i]
		// Cut block at next result boundary
		if end := strings.Index(block, `class="b_algo"`); end > 0 {
			block = block[:end]
		}

		// Extract URL and title from <h2><a href="...">title</a></h2>
		rawURL := extractBetween(block, `<h2><a href="`, `"`)
		if rawURL == "" {
			rawURL = extractBetween(block, `<h2> <a href="`, `"`)
		}
		title := extractBetween(block, `<h2><a href="`+rawURL+`">`, "</a>")
		if title == "" {
			title = extractBetween(block, `<h2>`, "</h2>")
		}
		title = stripHTMLTags(title)

		// Extract snippet from <p> tag
		snippet := extractBetween(block, "<p>", "</p>")
		snippet = stripHTMLTags(snippet)
		snippet = strings.TrimSpace(snippet)

		if title != "" && rawURL != "" && strings.HasPrefix(rawURL, "http") {
			results = append(results, searchResult{
				title:   title,
				url:     rawURL,
				snippet: snippet,
			})
		}
	}
	return results
}

type searchResult struct {
	title   string
	url     string
	snippet string
}

func parseHTMLSearchResults(html string, maxResults int) []searchResult {
	var results []searchResult

	// Simple extraction: look for result blocks
	// DuckDuckGo HTML format has class="result__title" and class="result__snippet"
	parts := strings.Split(html, "result__body")
	for i := 1; i < len(parts) && len(results) < maxResults; i++ {
		block := parts[i]

		title := extractBetween(block, `result__title">`, "</")
		if title == "" {
			title = extractBetween(block, `class="result__a"`, "</a>")
			title = stripHTMLTags(title)
		}

		rawURL := extractBetween(block, `href="`, `"`)
		if strings.HasPrefix(rawURL, "//duckduckgo.com/l/?uddg=") {
			// Decode DDG redirect URL
			rawURL = strings.TrimPrefix(rawURL, "//duckduckgo.com/l/?uddg=")
			if idx := strings.Index(rawURL, "&"); idx > 0 {
				rawURL = rawURL[:idx]
			}
			if decoded, err := url.QueryUnescape(rawURL); err == nil {
				rawURL = decoded
			}
		}

		snippet := extractBetween(block, `result__snippet">`, "</")
		snippet = stripHTMLTags(snippet)
		snippet = strings.TrimSpace(snippet)

		if title != "" && rawURL != "" {
			results = append(results, searchResult{
				title:   stripHTMLTags(title),
				url:     rawURL,
				snippet: snippet,
			})
		}
	}
	return results
}

func extractBetween(s, start, end string) string {
	idx := strings.Index(s, start)
	if idx < 0 {
		return ""
	}
	s = s[idx+len(start):]
	idx = strings.Index(s, end)
	if idx < 0 {
		return s
	}
	return s[:idx]
}

func stripHTMLTags(s string) string {
	var sb strings.Builder
	inTag := false
	for _, r := range s {
		if r == '<' {
			inTag = true
		} else if r == '>' {
			inTag = false
		} else if !inTag {
			sb.WriteRune(r)
		}
	}
	result := strings.TrimSpace(sb.String())
	// Decode common HTML entities
	result = strings.ReplaceAll(result, "&amp;", "&")
	result = strings.ReplaceAll(result, "&lt;", "<")
	result = strings.ReplaceAll(result, "&gt;", ">")
	result = strings.ReplaceAll(result, "&quot;", "\"")
	result = strings.ReplaceAll(result, "&#39;", "'")
	result = strings.ReplaceAll(result, "&nbsp;", " ")
	return result
}

// WebFetchTool fetches a web page's content.
type WebFetchTool struct {
	Proxy  string
	client *http.Client
}

func (t *WebFetchTool) getClient() *http.Client {
	if t.client != nil {
		return t.client
	}
	transport := &http.Transport{}
	if t.Proxy != "" {
		if u, err := url.Parse(t.Proxy); err == nil {
			transport.Proxy = http.ProxyURL(u)
		}
	}
	t.client = &http.Client{
		Transport: transport,
		Timeout:   30 * time.Second,
	}
	return t.client
}

func (t *WebFetchTool) Name() string { return "web_fetch" }

func (t *WebFetchTool) Description() string {
	return "Fetch the content of a web page and return it as text. Useful for reading documentation, articles, or any web content."
}

func (t *WebFetchTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"url": map[string]interface{}{
				"type":        "string",
				"description": "The URL to fetch.",
			},
			"max_length": map[string]interface{}{
				"type":        "integer",
				"description": "Maximum characters to return (default: 8000).",
			},
		},
		"required": []string{"url"},
	}
}

func (t *WebFetchTool) Execute(args map[string]interface{}) (string, error) {
	rawURL, _ := args["url"].(string)
	if rawURL == "" {
		return "", fmt.Errorf("url is required")
	}

	maxLength := 8000
	if v, ok := args["max_length"].(float64); ok && v > 0 {
		maxLength = int(v)
	}

	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; nanobot/1.0)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := t.getClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("fetching URL: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(maxLength*4)))
	if err != nil {
		return "", fmt.Errorf("reading response: %w", err)
	}

	content := string(body)
	contentType := resp.Header.Get("Content-Type")

	// Convert HTML to readable text
	if strings.Contains(contentType, "html") || strings.HasSuffix(rawURL, ".html") {
		content = htmlToText(content)
	}

	if len(content) > maxLength {
		content = content[:maxLength] + "\n... (truncated)"
	}

	return fmt.Sprintf("URL: %s\nStatus: %d\n\n%s", rawURL, resp.StatusCode, content), nil
}

func htmlToText(html string) string {
	// Remove script and style blocks
	html = removeHTMLBlock(html, "script")
	html = removeHTMLBlock(html, "style")
	html = removeHTMLBlock(html, "nav")
	html = removeHTMLBlock(html, "footer")
	html = removeHTMLBlock(html, "header")

	// Convert block elements to newlines
	for _, tag := range []string{"p", "div", "li", "h1", "h2", "h3", "h4", "h5", "h6", "br", "tr"} {
		html = strings.ReplaceAll(html, "<"+tag, "\n<"+tag)
		html = strings.ReplaceAll(html, "</"+tag+">", "\n")
	}

	// Strip remaining tags
	text := stripHTMLTags(html)

	// Clean up whitespace
	lines := strings.Split(text, "\n")
	var clean []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			clean = append(clean, line)
		}
	}

	return strings.Join(clean, "\n")
}

func removeHTMLBlock(html, tag string) string {
	lower := strings.ToLower(html)
	open := "<" + tag
	close := "</" + tag + ">"
	var sb strings.Builder
	for {
		start := strings.Index(strings.ToLower(html), open)
		if start < 0 {
			sb.WriteString(html)
			break
		}
		sb.WriteString(html[:start])
		end := strings.Index(strings.ToLower(html[start:]), close)
		if end < 0 {
			break
		}
		html = html[start+end+len(close):]
		_ = lower
	}
	return sb.String()
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
