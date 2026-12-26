package source

import (
	"fmt"
	"time"

	"github.com/mmcdole/gofeed"
	"github.com/sh-sunfaded/notification_client/internal/sink"
)

// RSSItem is one parsed feed entry.
type RSSItem struct {
	GUID      string
	Title     string
	Link      string
	Summary   string
	Published time.Time
}

// Feed is a parsed feed.
type Feed struct {
	Items []RSSItem
}

// RSSState is the persisted position of an RSS source.
type RSSState struct {
	Seen        map[string]bool `json:"seen"`
	Initialized bool            `json:"initialized"`
}

// GofeedParser adapts mmcdole/gofeed (design decision 14: one lightweight library).
type GofeedParser struct{}

// Parse fetches and parses the feed at feedURL.
func (GofeedParser) Parse(feedURL string) (*Feed, error) {
	f, err := gofeed.NewParser().ParseURL(feedURL)
	if err != nil {
		return nil, fmt.Errorf("rss parse: %w", err)
	}
	out := &Feed{}
	for _, item := range f.Items {
		published := item.PublishedParsed
		if published == nil {
			published = item.UpdatedParsed
		}
		var publishedAt time.Time
		if published != nil {
			publishedAt = *published
		}
		out.Items = append(out.Items, RSSItem{
			GUID:      item.GUID,
			Title:     item.Title,
			Link:      item.Link,
			Summary:   item.Description,
			Published: publishedAt,
		})
	}
	return out, nil
}

// RSSPollConfig controls RSS batch processing.
type RSSPollConfig struct {
	SourceName string
	Now        time.Time
}

func rssItemID(item RSSItem) string {
	if item.GUID != "" {
		return item.GUID
	}
	return item.Link
}

// ProcessRSS applies one fetched feed to the state.
// The baseline stores all current items as seen without notifying.
// A single new item notifies individually; multiple new items are summarized
// into one notification (decision 9).
func ProcessRSS(state RSSState, feed *Feed, cfg RSSPollConfig) (RSSState, []sink.Notification) {
	if state.Seen == nil {
		state.Seen = map[string]bool{}
	}
	if !state.Initialized {
		for _, item := range feed.Items {
			state.Seen[rssItemID(item)] = true
		}
		state.Initialized = true
		return state, nil
	}
	var fresh []RSSItem
	for _, item := range feed.Items {
		id := rssItemID(item)
		if !state.Seen[id] {
			state.Seen[id] = true
			fresh = append(fresh, item)
		}
	}
	if len(fresh) == 0 {
		return state, nil
	}
	if len(fresh) > 1 {
		summary := sink.Notification{
			Source:     cfg.SourceName,
			Title:      fmt.Sprintf("%d new", len(fresh)),
			OccurredAt: cfg.Now,
		}
		return state, []sink.Notification{summary}
	}
	item := fresh[0]
	published := item.Published
	if published.IsZero() {
		published = cfg.Now
	}
	note := sink.Notification{
		Source:     cfg.SourceName,
		Title:      item.Title,
		URL:        item.Link,
		Body:       item.Summary,
		OccurredAt: published,
	}
	return state, []sink.Notification{note}
}
