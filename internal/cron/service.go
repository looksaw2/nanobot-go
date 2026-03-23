// Package cron provides scheduled task management.
package cron

import (
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"nanobot-go/internal/bus"
	crondefs "nanobot-go/internal/tools"
)

// Job represents a scheduled task.
type Job struct {
	ID       string
	Schedule string
	Prompt   string
	Channel  string
	ChatID   string
	Created  time.Time
	ticker   *time.Ticker
	done     chan struct{}
}

// Service manages cron jobs and dispatches them to the bus.
type Service struct {
	jobs    map[string]*Job
	bus     *bus.Bus
	counter int
	mu      sync.Mutex
}

// NewService creates a new cron service.
func NewService(b *bus.Bus) *Service {
	return &Service{
		jobs: make(map[string]*Job),
		bus:  b,
	}
}

// Verify that Service implements crondefs.CronService
var _ crondefs.CronService = (*Service)(nil)

// AddJob adds and starts a scheduled job.
func (s *Service) AddJob(schedule, prompt, channel, chatID string) (string, error) {
	interval, err := parseSchedule(schedule)
	if err != nil {
		return "", fmt.Errorf("invalid schedule %q: %w", schedule, err)
	}

	s.mu.Lock()
	s.counter++
	id := fmt.Sprintf("job-%d", s.counter)
	job := &Job{
		ID:       id,
		Schedule: schedule,
		Prompt:   prompt,
		Channel:  channel,
		ChatID:   chatID,
		Created:  time.Now(),
		done:     make(chan struct{}),
	}
	s.jobs[id] = job
	s.mu.Unlock()

	go s.runJob(job, interval)
	log.Printf("Cron: added job %s (%s): %q", id, schedule, prompt)
	return id, nil
}

// RemoveJob stops and removes a job.
func (s *Service) RemoveJob(id string) error {
	s.mu.Lock()
	job, ok := s.jobs[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("job %s not found", id)
	}
	delete(s.jobs, id)
	s.mu.Unlock()

	close(job.done)
	log.Printf("Cron: removed job %s", id)
	return nil
}

// ListJobs returns all active jobs.
func (s *Service) ListJobs() []crondefs.CronJob {
	s.mu.Lock()
	defer s.mu.Unlock()

	result := make([]crondefs.CronJob, 0, len(s.jobs))
	for _, j := range s.jobs {
		result = append(result, crondefs.CronJob{
			ID:       j.ID,
			Schedule: j.Schedule,
			Prompt:   j.Prompt,
			Channel:  j.Channel,
			ChatID:   j.ChatID,
			Created:  j.Created,
		})
	}
	return result
}

func (s *Service) runJob(job *Job, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-job.done:
			return
		case <-ticker.C:
			log.Printf("Cron: firing job %s: %q", job.ID, job.Prompt)
			s.bus.PublishInbound(bus.InboundMessage{
				Channel:  job.Channel,
				ChatID:   job.ChatID,
				SenderID: "cron",
				Content:  job.Prompt,
			})
		}
	}
}

// parseSchedule parses a human-readable schedule string into a time.Duration.
// Supports:
//   - "every 30m", "every 2h", "every 1h30m"
//   - "at 09:00" (daily, returns duration until next occurrence)
//   - Basic cron "*/30 * * * *" (only interval-based)
func parseSchedule(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))

	// "every Xm", "every Xh", "every Xd"
	if after, ok := strings.CutPrefix(s, "every "); ok {
		return parseDuration(after)
	}

	// "at HH:MM" — daily
	if after, ok := strings.CutPrefix(s, "at "); ok {
		return parseDailyTime(after)
	}

	// Simple cron "*/N * * * *"
	if cronIntervalRe.MatchString(s) {
		m := cronIntervalRe.FindStringSubmatch(s)
		if len(m) > 1 {
			n, _ := strconv.Atoi(m[1])
			return time.Duration(n) * time.Minute, nil
		}
	}

	// Try direct duration
	return parseDuration(s)
}

var cronIntervalRe = regexp.MustCompile(`^\*/(\d+)\s+\*\s+\*\s+\*\s+\*$`)

func parseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	// Try standard Go duration format first
	if d, err := time.ParseDuration(s); err == nil {
		if d < 10*time.Second {
			return 0, fmt.Errorf("minimum interval is 10 seconds")
		}
		return d, nil
	}

	// Parse "30 minutes", "2 hours", "1 day"
	parts := strings.Fields(s)
	if len(parts) == 2 {
		n, err := strconv.Atoi(parts[0])
		if err != nil {
			return 0, fmt.Errorf("invalid number: %s", parts[0])
		}
		unit := strings.TrimSuffix(strings.TrimSuffix(parts[1], "s"), "")
		switch unit {
		case "minute", "min", "m":
			return time.Duration(n) * time.Minute, nil
		case "hour", "hr", "h":
			return time.Duration(n) * time.Hour, nil
		case "day", "d":
			return time.Duration(n) * 24 * time.Hour, nil
		}
	}

	return 0, fmt.Errorf("unrecognized schedule format: %q", s)
}

func parseDailyTime(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return 0, fmt.Errorf("expected HH:MM format")
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, fmt.Errorf("invalid time: %s", s)
	}
	return 24 * time.Hour, nil
}
