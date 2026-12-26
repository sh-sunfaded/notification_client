package source

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func rssItem(guid, title string) RSSItem {
	return RSSItem{
		GUID:      guid,
		Title:     title,
		Link:      "https://example.com/" + guid,
		Summary:   "body " + title,
		Published: time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC),
	}
}

func TestProcessRSSBaseline(t *testing.T) {
	feed := &Feed{Items: []RSSItem{rssItem("i1", "First"), rssItem("i2", "Second")}}
	state, notes := ProcessRSS(RSSState{}, feed, RSSPollConfig{SourceName: "yt", Now: time.Now()})
	if len(notes) != 0 {
		t.Errorf("baseline must not notify, got %d", len(notes))
	}
	if !state.Initialized || len(state.Seen) != 2 {
		t.Errorf("unexpected state: %+v", state)
	}
}

func TestProcessRSSSingleNew(t *testing.T) {
	state := RSSState{Seen: map[string]bool{"i1": true}, Initialized: true}
	feed := &Feed{Items: []RSSItem{rssItem("i1", "First"), rssItem("i2", "Second")}}
	_, notes := ProcessRSS(state, feed, RSSPollConfig{SourceName: "yt", Now: time.Now()})
	if len(notes) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(notes))
	}
	if notes[0].Title != "Second" || notes[0].URL != "https://example.com/i2" {
		t.Errorf("unexpected notification: %+v", notes[0])
	}
}

func TestProcessRSSMultipleNewSummary(t *testing.T) {
	state := RSSState{Seen: map[string]bool{}, Initialized: true}
	feed := &Feed{Items: []RSSItem{rssItem("i1", "First"), rssItem("i2", "Second")}}
	_, notes := ProcessRSS(state, feed, RSSPollConfig{SourceName: "yt", Now: time.Now()})
	if len(notes) != 1 || notes[0].Title != "2 new" {
		t.Errorf("expected one summary, got %+v", notes)
	}
}

func TestProcessRSSNoNew(t *testing.T) {
	state := RSSState{Seen: map[string]bool{"i1": true}, Initialized: true}
	feed := &Feed{Items: []RSSItem{rssItem("i1", "First")}}
	_, notes := ProcessRSS(state, feed, RSSPollConfig{SourceName: "yt", Now: time.Now()})
	if len(notes) != 0 {
		t.Errorf("expected no notifications, got %d", len(notes))
	}
}

func TestGofeedParser(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Test Feed</title>
    <item>
      <guid>item-1</guid>
      <title>First</title>
      <link>https://example.com/1</link>
      <description>First body</description>
      <pubDate>Sat, 26 Dec 2026 10:00:00 GMT</pubDate>
    </item>
  </channel>
</rss>`)
	}))
	defer server.Close()
	p := GofeedParser{}
	feed, err := p.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(feed.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(feed.Items))
	}
	item := feed.Items[0]
	if item.GUID != "item-1" || item.Title != "First" || item.Link != "https://example.com/1" {
		t.Errorf("unexpected item: %+v", item)
	}
	if item.Published.Year() != 2026 {
		t.Errorf("unexpected published: %s", item.Published)
	}
}

func TestRSSStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rss-state.json")
	want := RSSState{Seen: map[string]bool{"i1": true}, Initialized: true}
	if err := SaveStateAtomic(path, want); err != nil {
		t.Fatal(err)
	}
	var got RSSState
	if err := LoadStateInto(path, &got); err != nil {
		t.Fatal(err)
	}
	if !got.Initialized || !got.Seen["i1"] {
		t.Errorf("unexpected state: %+v", got)
	}
}
