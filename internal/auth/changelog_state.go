package auth

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type changelogState struct {
	LastSeenVersion string `json:"lastSeenVersion"`
}

// GetLastSeenVersion returns the last version the user dismissed the changelog
// for, or "" if no state file exists yet.
func GetLastSeenVersion() string {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(homeDir, ".dave", "changelog_state.json"))
	if err != nil {
		return ""
	}
	var s changelogState
	if err := json.Unmarshal(data, &s); err != nil {
		return ""
	}
	return s.LastSeenVersion
}

// SaveLastSeenVersion writes version to ~/.dave/changelog_state.json.
func SaveLastSeenVersion(version string) error {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(homeDir, ".dave")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	data, err := json.Marshal(changelogState{LastSeenVersion: version})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "changelog_state.json"), data, 0644)
}
