package source

import (
	"encoding/json"
	"errors"
	"os"
)

// State is the persisted polling position (cursor + baseline flag).
type State struct {
	Cursor      string `json:"cursor"`
	Initialized bool   `json:"initialized"`
}

// LoadState reads the state file. A missing file yields the zero state.
func LoadState(path string) (State, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return State{}, err
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return State{}, err
	}
	return s, nil
}

// SaveState writes the state atomically (tmp file + rename).
func SaveState(path string, s State) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
