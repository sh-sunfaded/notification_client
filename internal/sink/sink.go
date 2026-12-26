// Package sink delivers notifications to the configured destinations
// (notify-send, arbitrary command, webhook). Design decisions 6, 10, 13.
package sink

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/sh-sunfaded/notification_client/internal/config"
)

// Notification is the common payload delivered to every sink.
type Notification struct {
	Source     string
	Title      string
	URL        string
	Body       string
	OccurredAt time.Time
}

// Delayer delivers one notification.
type Delayer interface {
	Deliver(n Notification) error
}

// CommandRunner abstracts process execution so tests can fake it.
type CommandRunner func(name string, args ...string) error

func defaultRun(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// New builds a Delayer for a sink configuration. appName is the per-source
// notify-send app name (decision 10); it is unused by other sink types.
func New(s config.Sink, appName string) (Delayer, error) {
	switch s.Type {
	case "notify-send":
		return &NotifySend{AppName: appName, TimeoutMS: s.TimeoutMS, Run: defaultRun}, nil
	case "command":
		return &Command{Exec: s.Exec, Run: defaultRun}, nil
	case "webhook":
		method := s.Method
		if method == "" {
			method = "POST"
		}
		return &Webhook{URL: s.URL, Method: method, Client: &http.Client{Timeout: 10 * time.Second}}, nil
	default:
		return nil, fmt.Errorf("unknown sink type %q", s.Type)
	}
}
