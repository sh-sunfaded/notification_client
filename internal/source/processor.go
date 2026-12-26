package source

import (
	"fmt"
	"time"

	"github.com/sh-sunfaded/notification_client/internal/sink"
)

// PollConfig controls how one fetched batch is turned into notifications.
type PollConfig struct {
	SourceName     string
	IgnoreBots     bool
	StormThreshold int
	Now            time.Time
}

// Process applies one fetched batch to the state and decides notifications.
// The baseline (first run) stores the cursor without notifying.
func Process(state State, batch []RawNotification, nextAfter string, cfg PollConfig) (State, []sink.Notification) {
	if nextAfter != "" {
		state.Cursor = nextAfter
	}
	if !state.Initialized {
		state.Initialized = true
		return state, nil
	}
	var notes []sink.Notification
	for _, r := range batch {
		if cfg.IgnoreBots && r.Author.Bot {
			continue
		}
		notes = append(notes, ToNotification(cfg.SourceName, r))
	}
	if cfg.StormThreshold > 0 && len(notes) > cfg.StormThreshold {
		summary := sink.Notification{
			Source:     cfg.SourceName,
			Title:      fmt.Sprintf("%d new", len(notes)),
			OccurredAt: cfg.Now,
		}
		return state, []sink.Notification{summary}
	}
	return state, notes
}

// ToNotification maps a raw manybot notification to the common payload.
func ToNotification(sourceName string, r RawNotification) sink.Notification {
	n := sink.Notification{
		Source: sourceName,
		Title:  r.Author.Name,
		URL:    r.JumpURL,
		Body:   r.Content,
	}
	if t, err := time.Parse(time.RFC3339, r.CreatedAt); err == nil {
		n.OccurredAt = t
	}
	return n
}
