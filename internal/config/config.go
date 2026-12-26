// Package config loads and validates the notification_client configuration.
// The schema is a single JSON document with sources[] and sinks[] (design doc section 4).
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
)

// Source describes one notification source.
type Source struct {
	Type            string `json:"type"`
	Name            string `json:"name"`
	AppName         string `json:"app_name"`
	APIBase         string `json:"api_base"`
	GuildID         string `json:"guild_id"`
	PollIntervalSec int    `json:"poll_interval_sec"`
	APIKeyEnv       string `json:"api_key_env"`
	APIKeyFile      string `json:"api_key_file"`
	IgnoreBots      bool   `json:"ignore_bots"`
	StormThreshold  int    `json:"storm_threshold"`
	FeedURL         string `json:"feed_url"`
	SummaryEnabled  bool   `json:"summary_enabled"`
}

// Sink describes one notification destination.
type Sink struct {
	Type              string   `json:"type"`
	Name              string   `json:"name"`
	AppNameFromSource bool     `json:"app_name_from_source"`
	TimeoutMS         int      `json:"timeout_ms"`
	Exec              []string `json:"exec"`
	URL               string   `json:"url"`
	Method            string   `json:"method"`
}

// Config is the root of the configuration document.
type Config struct {
	StateFile string   `json:"state_file"`
	Sources   []Source `json:"sources"`
	Sinks     []Sink   `json:"sinks"`
}

// Load reads, strictly decodes (unknown fields are rejected), applies defaults,
// and validates the configuration at path.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return nil, errors.New("decode config: trailing data after JSON document")
	}
	cfg.applyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate config: %w", err)
	}
	return &cfg, nil
}

func (c *Config) applyDefaults() {
	for i := range c.Sinks {
		if c.Sinks[i].Type == "webhook" && c.Sinks[i].Method == "" {
			c.Sinks[i].Method = "POST"
		}
	}
}

// Validate checks the configuration against the design rules.
func (c *Config) Validate() error {
	if len(c.Sources) == 0 {
		return errors.New("sources must contain at least one entry")
	}
	if len(c.Sinks) == 0 {
		return errors.New("sinks must contain at least one entry")
	}
	sourceNames := map[string]bool{}
	for i, s := range c.Sources {
		if s.Name == "" {
			return fmt.Errorf("sources[%d].name is required", i)
		}
		if sourceNames[s.Name] {
			return fmt.Errorf("duplicate source name %q", s.Name)
		}
		sourceNames[s.Name] = true
		if s.PollIntervalSec <= 0 {
			return fmt.Errorf("sources[%d] (%s): poll_interval_sec must be positive", i, s.Name)
		}
		switch s.Type {
		case "manybot":
			if s.APIBase == "" {
				return fmt.Errorf("sources[%d] (%s): api_base is required", i, s.Name)
			}
			if s.GuildID == "" {
				return fmt.Errorf("sources[%d] (%s): guild_id is required", i, s.Name)
			}
			if s.APIKeyEnv == "" && s.APIKeyFile == "" {
				return fmt.Errorf("sources[%d] (%s): api_key_env or api_key_file is required", i, s.Name)
			}
		case "rss":
			if !isHTTPURL(s.FeedURL) {
				return fmt.Errorf("sources[%d] (%s): feed_url must be a valid http/https URL", i, s.Name)
			}
		default:
			return fmt.Errorf("sources[%d] (%s): unknown source type %q", i, s.Name, s.Type)
		}
	}
	sinkNames := map[string]bool{}
	for i, s := range c.Sinks {
		if s.Name == "" {
			return fmt.Errorf("sinks[%d].name is required", i)
		}
		if sinkNames[s.Name] {
			return fmt.Errorf("duplicate sink name %q", s.Name)
		}
		sinkNames[s.Name] = true
		switch s.Type {
		case "notify-send":
			if s.TimeoutMS < 0 {
				return fmt.Errorf("sinks[%d] (%s): timeout_ms must not be negative", i, s.Name)
			}
		case "command":
			if len(s.Exec) == 0 {
				return fmt.Errorf("sinks[%d] (%s): exec must contain at least one element", i, s.Name)
			}
		case "webhook":
			if !isHTTPURL(s.URL) {
				return fmt.Errorf("sinks[%d] (%s): url must be a valid http/https URL", i, s.Name)
			}
			if s.Method != "POST" && s.Method != "PUT" {
				return fmt.Errorf("sinks[%d] (%s): method must be POST or PUT", i, s.Name)
			}
		default:
			return fmt.Errorf("sinks[%d] (%s): unknown sink type %q", i, s.Name, s.Type)
		}
	}
	return nil
}

func isHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
