// Package daemon wires sources to sinks: polling loops, baseline/diff
// processing, state persistence, fan-out delivery, and error policy.
package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/sh-sunfaded/notification_client/internal/config"
	"github.com/sh-sunfaded/notification_client/internal/sink"
	"github.com/sh-sunfaded/notification_client/internal/source"
)

// ErrFatal is returned when a source hits a fatal error (401/403).
// The daemon has already notified once; main exits 0 so systemd does
// not enter a restart loop.
var ErrFatal = errors.New("fatal source error")

const (
	minBackoff = 30 * time.Second
	maxBackoff = 10 * time.Minute
)

// StateStore persists per-source state inside one JSON state file.
// Layout: {"sources": {"<name>": <per-source state>}}.
// All access is serialized so concurrent source goroutines cannot
// lose each other's updates.
type StateStore struct {
	mu   sync.Mutex
	path string
	data map[string]json.RawMessage
}

// NewStateStore loads the state file at path. A missing file starts empty.
// A leading ~/ is expanded to the user's home directory.
func NewStateStore(path string) (*StateStore, error) {
	s := &StateStore{path: expandHome(path), data: map[string]json.RawMessage{}}
	var doc struct {
		Sources map[string]json.RawMessage `json:"sources"`
	}
	if err := source.LoadStateInto(s.path, &doc); err != nil {
		return nil, err
	}
	if doc.Sources != nil {
		s.data = doc.Sources
	}
	return s, nil
}

func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

// Load decodes the named source's state into out.
// A missing entry leaves out unchanged.
func (s *StateStore) Load(name string, out any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, ok := s.data[name]
	if !ok {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// Save stores v as the named source's state and writes the file atomically.
func (s *StateStore) Save(name string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[name] = raw
	doc := struct {
		Sources map[string]json.RawMessage `json:"sources"`
	}{Sources: s.data}
	return source.SaveStateAtomic(s.path, doc)
}

// SourceRunner polls one source and returns new notifications.
// Implementations handle their own baseline and state persistence.
type SourceRunner interface {
	Name() string
	Interval() time.Duration
	Poll() ([]sink.Notification, error)
}

type manybotRunner struct {
	name     string
	interval time.Duration
	client   *source.Client
	store    *StateStore
	cfg      config.Source
	now      func() time.Time
}

func (r *manybotRunner) Name() string            { return r.name }
func (r *manybotRunner) Interval() time.Duration { return r.interval }

// Poll fetches one batch, applies baseline/diff/storm processing, and
// persists the cursor atomically.
func (r *manybotRunner) Poll() ([]sink.Notification, error) {
	var st source.State
	if err := r.store.Load(r.name, &st); err != nil {
		return nil, fmt.Errorf("load state: %w", err)
	}
	resp, err := r.client.Fetch(st.Cursor)
	if err != nil {
		return nil, err
	}
	next, notes := source.Process(st, resp.Notifications, resp.NextAfter, source.PollConfig{
		SourceName:     r.name,
		IgnoreBots:     r.cfg.IgnoreBots,
		StormThreshold: r.cfg.StormThreshold,
		Now:            r.now(),
	})
	if err := r.store.Save(r.name, next); err != nil {
		return nil, fmt.Errorf("save state: %w", err)
	}
	return notes, nil
}

type rssRunner struct {
	name     string
	interval time.Duration
	feedURL  string
	parser   source.GofeedParser
	store    *StateStore
	now      func() time.Time
}

func (r *rssRunner) Name() string            { return r.name }
func (r *rssRunner) Interval() time.Duration { return r.interval }

// Poll fetches one feed, applies baseline/diff processing, and persists
// the seen set atomically.
func (r *rssRunner) Poll() ([]sink.Notification, error) {
	var st source.RSSState
	if err := r.store.Load(r.name, &st); err != nil {
		return nil, fmt.Errorf("load state: %w", err)
	}
	feed, err := r.parser.Parse(r.feedURL)
	if err != nil {
		return nil, err
	}
	next, notes := source.ProcessRSS(st, feed, source.RSSPollConfig{
		SourceName: r.name,
		Now:        r.now(),
	})
	if err := r.store.Save(r.name, next); err != nil {
		return nil, fmt.Errorf("save state: %w", err)
	}
	return notes, nil
}

// NewSourceRunner builds the runner for one source configuration.
// The manybot API key is read from the environment or key file only.
func NewSourceRunner(cfg config.Source, store *StateStore) (SourceRunner, error) {
	interval := time.Duration(cfg.PollIntervalSec) * time.Second
	switch cfg.Type {
	case "manybot":
		token, err := source.LoadToken(cfg.APIKeyEnv, cfg.APIKeyFile)
		if err != nil {
			return nil, fmt.Errorf("source %s: %w", cfg.Name, err)
		}
		return &manybotRunner{
			name:     cfg.Name,
			interval: interval,
			client:   &source.Client{APIBase: cfg.APIBase, GuildID: cfg.GuildID, Token: token},
			store:    store,
			cfg:      cfg,
			now:      time.Now,
		}, nil
	case "rss":
		return &rssRunner{
			name:     cfg.Name,
			interval: interval,
			feedURL:  cfg.FeedURL,
			store:    store,
			now:      time.Now,
		}, nil
	default:
		return nil, fmt.Errorf("unknown source type %q", cfg.Type)
	}
}

// Daemon polls all sources and fans each notification out to every sink
// configured for the notifying source.
type Daemon struct {
	runners   []SourceRunner
	delayers  map[string][]sink.Delayer
	logger    *log.Logger
	once      bool
}

// New builds a Daemon from the validated configuration.
// For notify-send, the app name is the source's app_name (decision 10)
// when app_name_from_source is set, otherwise the sink name.
func New(cfg *config.Config, logger *log.Logger, once bool) (*Daemon, error) {
	store, err := NewStateStore(cfg.StateFile)
	if err != nil {
		return nil, err
	}
	if logger == nil {
		logger = log.New(os.Stderr, "", log.LstdFlags)
	}
	d := &Daemon{
		delayers: map[string][]sink.Delayer{},
		logger:   logger,
		once:     once,
	}
	for _, sc := range cfg.Sources {
		r, err := NewSourceRunner(sc, store)
		if err != nil {
			return nil, err
		}
		d.runners = append(d.runners, r)
		appName := sc.Name
		if sc.AppName != "" {
			appName = sc.AppName
		}
		for _, kc := range cfg.Sinks {
			name := kc.Name
			if kc.AppNameFromSource {
				name = appName
			}
			dlv, err := sink.New(kc, name)
			if err != nil {
				return nil, err
			}
			d.delayers[r.Name()] = append(d.delayers[r.Name()], dlv)
		}
	}
	return d, nil
}

// Run polls all sources. In once mode every source is polled a single
// time and then Run returns. In daemon mode each source is polled on its
// own interval until ctx is cancelled or a source reports a fatal error.
func (d *Daemon) Run(ctx context.Context) error {
	if d.once {
		return d.runOnce()
	}
	fatal := make(chan error, len(d.runners))
	var wg sync.WaitGroup
	for _, r := range d.runners {
		wg.Add(1)
		go func(r SourceRunner) {
			defer wg.Done()
			d.runSource(ctx, r, fatal)
		}(r)
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-ctx.Done():
		wg.Wait()
		return nil
	case err := <-fatal:
		return err
	case <-done:
		return nil
	}
}

func (d *Daemon) runOnce() error {
	for _, r := range d.runners {
		notes, err := r.Poll()
		if err != nil {
			var fatalErr *source.FatalError
			if errors.As(err, &fatalErr) {
				d.notifyFatal(r.Name(), err)
				return ErrFatal
			}
			d.logger.Printf("source %s: %v", r.Name(), err)
			continue
		}
		for _, n := range notes {
			d.deliver(r.Name(), n)
		}
	}
	return nil
}

func (d *Daemon) runSource(ctx context.Context, r SourceRunner, fatal chan<- error) {
	backoff := minBackoff
	for {
		notes, err := r.Poll()
		if err != nil {
			var fatalErr *source.FatalError
			if errors.As(err, &fatalErr) {
				d.notifyFatal(r.Name(), err)
				fatal <- ErrFatal
				return
			}
			d.logger.Printf("source %s: %v (retry in %s)", r.Name(), err, backoff)
			if !sleepContext(ctx, backoff) {
				return
			}
			backoff = nextBackoff(backoff)
			continue
		}
		backoff = minBackoff
		for _, n := range notes {
			d.deliver(r.Name(), n)
		}
		if !sleepContext(ctx, r.Interval()) {
			return
		}
	}
}

// deliver sends n to every sink of sourceName. A sink failure is logged
// and does not stop the remaining sinks.
func (d *Daemon) deliver(sourceName string, n sink.Notification) {
	for _, dlv := range d.delayers[sourceName] {
		if err := dlv.Deliver(n); err != nil {
			d.logger.Printf("sink delivery failed (source %s): %v", sourceName, err)
		}
	}
}

// notifyFatal sends the single fatal notification required by the 401/403
// policy before the process exits 0.
func (d *Daemon) notifyFatal(sourceName string, cause error) {
	d.deliver(sourceName, sink.Notification{
		Source:     sourceName,
		Title:      "notification_client fatal",
		Body:       cause.Error(),
		OccurredAt: time.Now(),
	})
}

func nextBackoff(current time.Duration) time.Duration {
	next := current * 2
	if next > maxBackoff || next < current {
		return maxBackoff
	}
	return next
}

// sleepContext waits d or until ctx is cancelled. It reports whether the
// full delay elapsed.
func sleepContext(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
