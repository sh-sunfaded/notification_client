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
	var s State
	if err := LoadStateInto(path, &s); err != nil {
		return State{}, err
	}
	return s, nil
}

// SaveState writes the state atomically (tmp file + rename).
func SaveState(path string, s State) error {
	return SaveStateAtomic(path, s)
}

// LoadStateInto decodes a JSON state file into out.
// A missing file leaves out unchanged.
func LoadStateInto(path string, out any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

// SaveStateAtomic writes v as JSON atomically (tmp file + rename).
func SaveStateAtomic(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
