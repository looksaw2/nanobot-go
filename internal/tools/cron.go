// Package tools provides built-in tool implementations.
package tools

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// CronJob represents a scheduled task.
type CronJob struct {
	ID       string
	Schedule string
	Prompt   string
	Channel  string
	ChatID   string
	Created  time.Time
}

// CronService interface for managing cron jobs.
type CronService interface {
	AddJob(schedule, prompt, channel, chatID string) (string, error)
	RemoveJob(id string) error
	ListJobs() []CronJob
}

// CronTool manages scheduled tasks.
type CronTool struct {
	service CronService
	channel string
	chatID  string
	mu      sync.Mutex
}

// NewCronTool creates a new cron tool.
func NewCronTool(service CronService) *CronTool {
	return &CronTool{service: service}
}

func (t *CronTool) Name() string { return "cron" }

func (t *CronTool) Description() string {
	return "Manage scheduled tasks. Use 'add' to schedule a task, 'remove' to delete it, or 'list' to see all tasks. Schedule formats: 'every 30m', 'every 2h', 'at 09:00', or cron expression '0 9 * * *'."
}

func (t *CronTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"action": map[string]interface{}{
				"type":        "string",
				"enum":        []string{"add", "remove", "list"},
				"description": "The action to perform.",
			},
			"schedule": map[string]interface{}{
				"type":        "string",
				"description": "Schedule expression: 'every 30m', 'every 2h', 'at 09:00', or cron '0 9 * * *'.",
			},
			"prompt": map[string]interface{}{
				"type":        "string",
				"description": "The task prompt to execute on schedule.",
			},
			"job_id": map[string]interface{}{
				"type":        "string",
				"description": "Job ID for the 'remove' action.",
			},
		},
		"required": []string{"action"},
	}
}

func (t *CronTool) Execute(args map[string]interface{}) (string, error) {
	action, _ := args["action"].(string)

	t.mu.Lock()
	channel := t.channel
	chatID := t.chatID
	t.mu.Unlock()

	switch action {
	case "add":
		schedule, _ := args["schedule"].(string)
		prompt, _ := args["prompt"].(string)
		if schedule == "" || prompt == "" {
			return "", fmt.Errorf("schedule and prompt are required for 'add'")
		}
		id, err := t.service.AddJob(schedule, prompt, channel, chatID)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Scheduled job %s: %q at %s", id, prompt, schedule), nil

	case "remove":
		jobID, _ := args["job_id"].(string)
		if jobID == "" {
			return "", fmt.Errorf("job_id is required for 'remove'")
		}
		if err := t.service.RemoveJob(jobID); err != nil {
			return "", err
		}
		return fmt.Sprintf("Removed job %s", jobID), nil

	case "list":
		jobs := t.service.ListJobs()
		if len(jobs) == 0 {
			return "No scheduled jobs.", nil
		}
		var sb strings.Builder
		sb.WriteString("Scheduled jobs:\n")
		for _, j := range jobs {
			fmt.Fprintf(&sb, "  %s: %q (%s)\n", j.ID, j.Prompt, j.Schedule)
		}
		return sb.String(), nil

	default:
		return "", fmt.Errorf("unknown action: %s (use 'add', 'remove', or 'list')", action)
	}
}

// SetContext updates the routing context for scheduled jobs.
func (t *CronTool) SetContext(channel, chatID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.channel = channel
	t.chatID = chatID
}
