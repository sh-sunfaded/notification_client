package daemon

import (
	"context"
	"errors"
	"io"
	"log"
	"path/filepath"
	"testing"
	"time"

	"github.com/sh-sunfaded/notification_client/internal/sink"
	"github.com/sh-sunfaded/notification_client/internal/source"
)

type fakeRunner struct {
	name     string
	interval time.Duration
	notes    []sink.Notification
	err      error
	polls    int
}

func (f *fakeRunner) Name() string            { return f.name }
func (f *fakeRunner) Interval() time.Duration { return f.interval }
func (f *fakeRunner) Poll() ([]sink.Notification, error) {
	f.polls++
	return f.notes, f.err
}

type recordingDelayer struct {
	notes []sink.Notification
	err   error
}

func (r *recordingDelayer) Deliver(n sink.Notification) error {
	r.notes = append(r.notes, n)
	return r.err
}

func newTestDaemon(runners []SourceRunner, deliverers map[string][]sink.Delayer, once bool) *Daemon {
	return &Daemon{
		runners:  runners,
		delayers: deliverers,
		logger:   log.New(io.Discard, "", 0),
		once:     once,
	}
}

func TestRunOnceDeliversToSourceSinks(t *testing.T) {
	note := sink.Notification{Source: "a", Title: "hello", OccurredAt: time.Now()}
	ra := &fakeRunner{name: "a", notes: []sink.Notification{note}}
	rb := &fakeRunner{name: "b"}
	da := &recordingDelayer{}
	db := &recordingDelayer{}
	d := newTestDaemon(
		[]SourceRunner{ra, rb},
		map[string][]sink.Delayer{"a": {da}, "b": {db}},
		true,
	)
	if err := d.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if ra.polls != 1 || rb.polls != 1 {
		t.Fatalf("polls = %d/%d, want 1/1", ra.polls, rb.polls)
	}
	if len(da.notes) != 1 || da.notes[0].Title != "hello" {
		t.Fatalf("sink a notes = %+v", da.notes)
	}
	if len(db.notes) != 0 {
		t.Fatalf("sink b should not receive notes: %+v", db.notes)
	}
}

func TestRunOnceFatalNotifiesAndReturnsErrFatal(t *testing.T) {
	rf := &fakeRunner{name: "a", err: &source.FatalError{Status: "401 Unauthorized"}}
	rec := &recordingDelayer{}
	d := newTestDaemon(
		[]SourceRunner{rf},
		map[string][]sink.Delayer{"a": {rec}},
		true,
	)
	err := d.Run(context.Background())
	if !errors.Is(err, ErrFatal) {
		t.Fatalf("err = %v, want ErrFatal", err)
	}
	if len(rec.notes) != 1 {
		t.Fatalf("fatal notification count = %d, want 1", len(rec.notes))
	}
}

func TestDeliverContinuesAfterSinkError(t *testing.T) {
	bad := &recordingDelayer{err: errors.New("boom")}
	good := &recordingDelayer{}
	d := newTestDaemon(nil, map[string][]sink.Delayer{"a": {bad, good}}, true)
	d.deliver("a", sink.Notification{Source: "a", Title: "x"})
	if len(bad.notes) != 1 || len(good.notes) != 1 {
		t.Fatalf("bad=%d good=%d, want 1/1", len(bad.notes), len(good.notes))
	}
}

func TestStateStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	store, err := NewStateStore(path)
	if err != nil {
		t.Fatalf("NewStateStore: %v", err)
	}
	mb := source.State{Cursor: "cursor-1", Initialized: true}
	if err := store.Save("mb", mb); err != nil {
		t.Fatalf("Save: %v", err)
	}
	rss := source.RSSState{Seen: map[string]bool{"id-1": true}, Initialized: true}
	if err := store.Save("yt", rss); err != nil {
		t.Fatalf("Save rss: %v", err)
	}
	store2, err := NewStateStore(path)
	if err != nil {
		t.Fatalf("NewStateStore reload: %v", err)
	}
	var gotMB source.State
	if err := store2.Load("mb", &gotMB); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if gotMB != mb {
		t.Fatalf("mb state = %+v, want %+v", gotMB, mb)
	}
	var gotRSS source.RSSState
	if err := store2.Load("yt", &gotRSS); err != nil {
		t.Fatalf("Load rss: %v", err)
	}
	if !gotRSS.Initialized || !gotRSS.Seen["id-1"] {
		t.Fatalf("rss state = %+v", gotRSS)
	}
	var zero source.State
	if err := store2.Load("missing", &zero); err != nil {
		t.Fatalf("Load missing: %v", err)
	}
	if zero != (source.State{}) {
		t.Fatalf("missing state = %+v, want zero", zero)
	}
}

func TestNextBackoff(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want time.Duration
	}{
		{30 * time.Second, time.Minute},
		{time.Minute, 2 * time.Minute},
		{5 * time.Minute, maxBackoff},
		{maxBackoff, maxBackoff},
	}
	for _, c := range cases {
		if got := nextBackoff(c.in); got != c.want {
			t.Errorf("nextBackoff(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}
