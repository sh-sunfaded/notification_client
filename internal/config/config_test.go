package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validConfig = `{
  "state_file": "/tmp/state.json",
  "sources": [
    {
      "type": "manybot",
      "name": "manybot-discord",
      "api_base": "https://example.com/api/v1",
      "guild_id": "1234567890",
      "poll_interval_sec": 45,
      "api_key_env": "NOTIFICATION_CLIENT_API_KEY",
      "ignore_bots": true,
      "storm_threshold": 5
    },
    {
      "type": "rss",
      "name": "youtube-main",
      "feed_url": "https://www.youtube.com/feeds/videos.xml?channel_id=UCexample",
      "poll_interval_sec": 900,
      "summary_enabled": true
    }
  ],
  "sinks": [
    { "type": "notify-send", "name": "mako", "app_name_from_source": true, "timeout_ms": 0 },
    { "type": "command", "name": "custom", "exec": ["/bin/echo", "{title}"] },
    { "type": "webhook", "name": "chat", "url": "https://example.com/hook" }
  ]
}`

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadValid(t *testing.T) {
	cfg, err := Load(writeTemp(t, validConfig))
	if err != nil {
		t.Fatalf("expected valid config, got error: %v", err)
	}
	if len(cfg.Sources) != 2 || len(cfg.Sinks) != 3 {
		t.Fatalf("unexpected counts: %d sources, %d sinks", len(cfg.Sources), len(cfg.Sinks))
	}
	if cfg.Sinks[2].Method != "POST" {
		t.Errorf("webhook method default = %q, want POST", cfg.Sinks[2].Method)
	}
}

func TestLoadRejects(t *testing.T) {
	cases := []struct {
		name string
		doc  string
	}{
		{"unknown field", strings.Replace(validConfig, "\"state_file\":", "\"unknown_key\":", 1)},
		{"trailing data", validConfig + " {}"},
		{"empty sources", `{"sources": [], "sinks": [{"type": "notify-send", "name": "a"}]}`},
		{"empty sinks", `{"sources": [{"type": "rss", "name": "r", "feed_url": "https://example.com/feed", "poll_interval_sec": 60}], "sinks": []}`},
		{"unknown source type", strings.Replace(validConfig, "\"type\": \"manybot\"", "\"type\": \"bogus\"", 1)},
		{"manybot missing guild id", strings.Replace(validConfig, "\"guild_id\": \"1234567890\",", "", 1)},
		{"manybot missing key reference", strings.Replace(validConfig, "\"api_key_env\": \"NOTIFICATION_CLIENT_API_KEY\",", "", 1)},
		{"rss bad url scheme", strings.Replace(validConfig, "https://www.youtube.com/feeds/videos.xml?channel_id=UCexample", "ftp://example.com/feed", 1)},
		{"non positive poll interval", strings.Replace(validConfig, "\"poll_interval_sec\": 45", "\"poll_interval_sec\": 0", 1)},
		{"duplicate source name", strings.Replace(validConfig, "\"name\": \"youtube-main\"", "\"name\": \"manybot-discord\"", 1)},
		{"command empty exec", strings.Replace(validConfig, "\"exec\": [\"/bin/echo\", \"{title}\"]", "\"exec\": []", 1)},
		{"webhook bad url", strings.Replace(validConfig, "\"url\": \"https://example.com/hook\"", "\"url\": \"notaurl\"", 1)},
		{"unknown sink type", strings.Replace(validConfig, "\"type\": \"notify-send\"", "\"type\": \"bogus\"", 1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Load(writeTemp(t, tc.doc)); err == nil {
				t.Errorf("expected error for case %q, got nil", tc.name)
			}
		})
	}
}
