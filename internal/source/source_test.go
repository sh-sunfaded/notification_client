package source

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func makeRaw(id string, bot bool) RawNotification {
	var r RawNotification
	r.ID = id
	r.Content = "content " + id
	r.JumpURL = "https://example.com/" + id
	r.CreatedAt = "2026-12-26T10:00:00Z"
	r.Author.Name = "author " + id
	r.Author.Bot = bot
	return r
}

func TestProcessBaseline(t *testing.T) {
	state, notes := Process(State{}, []RawNotification{makeRaw("1", false), makeRaw("2", false)}, "cursor1", PollConfig{SourceName: "mb", Now: time.Now()})
	if len(notes) != 0 {
		t.Errorf("baseline must not notify, got %d", len(notes))
	}
	if !state.Initialized || state.Cursor != "cursor1" {
		t.Errorf("unexpected state: %+v", state)
	}
}

func TestProcessDiff(t *testing.T) {
	st := State{Cursor: "c0", Initialized: true}
	state, notes := Process(st, []RawNotification{makeRaw("1", false), makeRaw("2", false)}, "c1", PollConfig{SourceName: "mb", IgnoreBots: true, Now: time.Now()})
	if len(notes) != 2 {
		t.Fatalf("expected 2 notifications, got %d", len(notes))
	}
	if notes[0].Title != "author 1" || notes[0].Body != "content 1" || notes[0].URL != "https://example.com/1" {
		t.Errorf("unexpected notification: %+v", notes[0])
	}
	if notes[0].OccurredAt.Format(time.RFC3339) != "2026-12-26T10:00:00Z" {
		t.Errorf("unexpected occurred_at: %s", notes[0].OccurredAt.Format(time.RFC3339))
	}
	if state.Cursor != "c1" {
		t.Errorf("cursor = %q, want c1", state.Cursor)
	}
}

func TestProcessBotExcluded(t *testing.T) {
	st := State{Cursor: "c0", Initialized: true}
	_, notes := Process(st, []RawNotification{makeRaw("1", true), makeRaw("2", false)}, "c1", PollConfig{SourceName: "mb", IgnoreBots: true, Now: time.Now()})
	if len(notes) != 1 || notes[0].Title != "author 2" {
		t.Errorf("expected only the non-bot notification, got %+v", notes)
	}
}

func TestProcessStormSummary(t *testing.T) {
	st := State{Cursor: "c0", Initialized: true}
	batch := []RawNotification{makeRaw("1", false), makeRaw("2", false), makeRaw("3", false)}
	_, notes := Process(st, batch, "c1", PollConfig{SourceName: "mb", StormThreshold: 2, Now: time.Now()})
	if len(notes) != 1 || notes[0].Title != "3 new" {
		t.Errorf("expected one summary, got %+v", notes)
	}
}

func TestClientFatal401(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	c := &Client{APIBase: server.URL, GuildID: "g", Token: "t", HTTP: server.Client()}
	_, err := c.Fetch("")
	var fatal *FatalError
	if !errors.As(err, &fatal) {
		t.Errorf("expected FatalError, got %v", err)
	}
}

func TestClientFetchOK(t *testing.T) {
	var gotAuth, gotAfter string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAfter = r.URL.Query().Get("after")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true,"guild_id":"g","notifications":[{"id":"1","content":"hi","jump_url":"https://example.com/1","created_at":"2026-12-26T10:00:00Z","author":{"name":"a","bot":false}}],"next_after":"c9"}`)
	}))
	defer server.Close()
	c := &Client{APIBase: server.URL, GuildID: "g", Token: "token123", HTTP: server.Client()}
	resp, err := c.Fetch("c0")
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer token123" {
		t.Errorf("authorization = %q", gotAuth)
	}
	if gotAfter != "c0" {
		t.Errorf("after = %q", gotAfter)
	}
	if resp.NextAfter != "c9" || len(resp.Notifications) != 1 {
		t.Errorf("unexpected response: %+v", resp)
	}
}

func TestStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := SaveState(path, State{Cursor: "c1", Initialized: true}); err != nil {
		t.Fatal(err)
	}
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Cursor != "c1" || !st.Initialized {
		t.Errorf("unexpected state: %+v", st)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Error("tmp file should not remain after rename")
	}
	missing, err := LoadState(filepath.Join(dir, "missing.json"))
	if err != nil || missing.Cursor != "" {
		t.Errorf("missing file should yield zero state, got %+v, %v", missing, err)
	}
}

func TestLoadToken(t *testing.T) {
	t.Setenv("TEST_NC_TOKEN", "secret-value")
	tok, err := LoadToken("TEST_NC_TOKEN", "")
	if err != nil || tok != "secret-value" {
		t.Errorf("env token = %q, %v", tok, err)
	}
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "key.secret")
	if err := os.WriteFile(keyPath, []byte("  file-token  "), 0o600); err != nil {
		t.Fatal(err)
	}
	tok2, err := LoadToken("", keyPath)
	if err != nil || tok2 != "file-token" {
		t.Errorf("file token = %q, %v", tok2, err)
	}
	if _, err := LoadToken("", ""); err == nil {
		t.Error("expected error when no key source is configured")
	}
}
