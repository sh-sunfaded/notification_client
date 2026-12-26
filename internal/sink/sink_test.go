package sink

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/sh-sunfaded/notification_client/internal/config"
)

func testNotification() Notification {
	return Notification{
		Source:     "manybot-discord",
		Title:      "hello",
		URL:        "https://example.com/jump",
		Body:       "world",
		OccurredAt: time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC),
	}
}

func TestNotifySendArgs(t *testing.T) {
	var gotName string
	var gotArgs []string
	s := &NotifySend{
		AppName:   "manybot-discord",
		TimeoutMS: 25000,
		Run: func(name string, args ...string) error {
			gotName = name
			gotArgs = args
			return nil
		},
	}
	if err := s.Deliver(testNotification()); err != nil {
		t.Fatal(err)
	}
	if gotName != "notify-send" {
		t.Errorf("name = %q", gotName)
	}
	want := []string{"-a", "manybot-discord", "-t", "25000", "hello", "world https://example.com/jump"}
	if !reflect.DeepEqual(gotArgs, want) {
		t.Errorf("args = %v, want %v", gotArgs, want)
	}
}

func TestNotifySendNoTimeout(t *testing.T) {
	var gotArgs []string
	s := &NotifySend{AppName: "app", Run: func(name string, args ...string) error {
		gotArgs = args
		return nil
	}}
	if err := s.Deliver(testNotification()); err != nil {
		t.Fatal(err)
	}
	for _, a := range gotArgs {
		if a == "-t" {
			t.Error("-t must not be passed when TimeoutMS is 0")
		}
	}
}

func TestCommandSubstitution(t *testing.T) {
	var gotName string
	var gotArgs []string
	c := &Command{
		Exec: []string{"/bin/echo", "{source}", "{title}", "{url}", "{occurred_at}"},
		Run: func(name string, args ...string) error {
			gotName = name
			gotArgs = args
			return nil
		},
	}
	if err := c.Deliver(testNotification()); err != nil {
		t.Fatal(err)
	}
	if gotName != "/bin/echo" {
		t.Errorf("name = %q", gotName)
	}
	want := []string{"manybot-discord", "hello", "https://example.com/jump", "2026-12-26T10:00:00Z"}
	if !reflect.DeepEqual(gotArgs, want) {
		t.Errorf("args = %v, want %v", gotArgs, want)
	}
}

func TestCommandRealEcho(t *testing.T) {
	c := &Command{Exec: []string{"/bin/echo", "{title}"}, Run: defaultRun}
	if err := c.Deliver(testNotification()); err != nil {
		t.Fatal(err)
	}
}

func TestCommandEmptyExec(t *testing.T) {
	c := &Command{Exec: []string{}, Run: defaultRun}
	if err := c.Deliver(testNotification()); err == nil {
		t.Error("expected error for empty exec")
	}
}

func TestWebhookDeliversJSON(t *testing.T) {
	var gotMethod string
	var gotPayload map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode body: %v", err)
		}
		gotPayload = payload
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	w := &Webhook{URL: server.URL, Method: "POST", Client: server.Client()}
	if err := w.Deliver(testNotification()); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %q", gotMethod)
	}
	if gotPayload["source"] != "manybot-discord" || gotPayload["title"] != "hello" ||
		gotPayload["url"] != "https://example.com/jump" || gotPayload["body"] != "world" ||
		gotPayload["occurred_at"] != "2026-12-26T10:00:00Z" {
		t.Errorf("unexpected payload: %v", gotPayload)
	}
}

func TestWebhookNon2xx(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	w := &Webhook{URL: server.URL, Client: server.Client()}
	if err := w.Deliver(testNotification()); err == nil {
		t.Error("expected error for 500 response")
	}
}

func TestNewUnknownType(t *testing.T) {
	if _, err := New(config.Sink{Type: "bogus"}, "app"); err == nil {
		t.Error("expected error for unknown sink type")
	}
}

func TestNewDefaultsWebhookMethod(t *testing.T) {
	d, err := New(config.Sink{Type: "webhook", URL: "https://example.com/hook"}, "app")
	if err != nil {
		t.Fatal(err)
	}
	w, ok := d.(*Webhook)
	if !ok {
		t.Fatalf("expected *Webhook, got %T", d)
	}
	if w.Method != "POST" {
		t.Errorf("method = %q, want POST", w.Method)
	}
}
