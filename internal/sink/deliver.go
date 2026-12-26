package sink

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// NotifySend delivers via the notify-send command.
type NotifySend struct {
	AppName   string
	TimeoutMS int
	Run       CommandRunner
}

// Deliver sends the notification with notify-send. The URL, when present,
// is appended to the body separated by a space.
func (s *NotifySend) Deliver(n Notification) error {
	args := []string{}
	if s.AppName != "" {
		args = append(args, "-a", s.AppName)
	}
	if s.TimeoutMS > 0 {
		args = append(args, "-t", strconv.Itoa(s.TimeoutMS))
	}
	body := n.Body
	if n.URL != "" {
		body = body + " " + n.URL
	}
	args = append(args, n.Title, body)
	return s.Run("notify-send", args...)
}

// Command delivers by executing the configured command with placeholder substitution.
type Command struct {
	Exec []string
	Run  CommandRunner
}

// Deliver executes Exec with {source}/{title}/{url}/{body}/{occurred_at} replaced.
func (c *Command) Deliver(n Notification) error {
	if len(c.Exec) == 0 {
		return fmt.Errorf("command sink: exec is empty")
	}
	replacements := map[string]string{
		"{source}":      n.Source,
		"{title}":       n.Title,
		"{url}":         n.URL,
		"{body}":        n.Body,
		"{occurred_at}": n.OccurredAt.Format(time.RFC3339),
	}
	argv := make([]string, len(c.Exec))
	for i, arg := range c.Exec {
		for k, v := range replacements {
			arg = strings.ReplaceAll(arg, k, v)
		}
		argv[i] = arg
	}
	return c.Run(argv[0], argv[1:]...)
}

// Webhook delivers a JSON payload via HTTP (decision 13).
type Webhook struct {
	URL    string
	Method string
	Client *http.Client
}

type webhookPayload struct {
	Source     string `json:"source"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	Body       string `json:"body"`
	OccurredAt string `json:"occurred_at"`
}

// Deliver POSTs (or PUTs) the notification as JSON and requires a 2xx status.
func (w *Webhook) Deliver(n Notification) error {
	payload := webhookPayload{
		Source:     n.Source,
		Title:      n.Title,
		URL:        n.URL,
		Body:       n.Body,
		OccurredAt: n.OccurredAt.Format(time.RFC3339),
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("webhook marshal: %w", err)
	}
	method := w.Method
	if method == "" {
		method = http.MethodPost
	}
	req, err := http.NewRequest(method, w.URL, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("webhook request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	client := w.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("webhook send: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook status: %s", resp.Status)
	}
	return nil
}
