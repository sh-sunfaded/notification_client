// Package source implements notification sources. The manybot source is the
// first port from the C# implementation (design decision 7: simplified onto
// the common base).
package source

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// FatalError marks 401/403 responses: the daemon notifies once and exits 0
// to avoid a systemd restart loop.
type FatalError struct {
	Status string
}

func (e *FatalError) Error() string { return "fatal: " + e.Status }

// RawNotification is one entry of the manybot notifications array.
type RawNotification struct {
	ID        string `json:"id"`
	Content   string `json:"content"`
	JumpURL   string `json:"jump_url"`
	CreatedAt string `json:"created_at"`
	IsForYou  bool   `json:"is_for_you"`
	Author    struct {
		Name string `json:"name"`
		Bot  bool   `json:"bot"`
	} `json:"author"`
}

// Response is the manybot notifications endpoint response.
type Response struct {
	OK            bool              `json:"ok"`
	GuildID       string            `json:"guild_id"`
	Notifications []RawNotification `json:"notifications"`
	NextAfter     string            `json:"next_after"`
}

// Client calls the manybot API.
type Client struct {
	APIBase string
	GuildID string
	Token   string
	HTTP    *http.Client
}

// Fetch retrieves notifications after the given cursor.
func (c *Client) Fetch(after string) (*Response, error) {
	base := strings.TrimRight(c.APIBase, "/")
	u := fmt.Sprintf("%s/guilds/%s/notifications?limit=100", base, c.GuildID)
	if after != "" {
		u += "&after=" + url.QueryEscape(after)
	}
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("manybot request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, &FatalError{Status: resp.Status}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("manybot status: %s", resp.Status)
	}
	var out Response
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("manybot decode: %w", err)
	}
	return &out, nil
}

// LoadToken reads the API key from the environment variable or key file.
// The key is never written to logs, config, or state.
func LoadToken(envName, keyFile string) (string, error) {
	if envName != "" {
		if v := os.Getenv(envName); v != "" {
			return v, nil
		}
	}
	if keyFile != "" {
		path := keyFile
		if strings.HasPrefix(path, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			path = filepath.Join(home, path[2:])
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read key file: %w", err)
		}
		return strings.TrimSpace(string(data)), nil
	}
	return "", errors.New("no API key source: api_key_env or api_key_file is required")
}
