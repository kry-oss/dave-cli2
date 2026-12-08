package auth

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kry-oss/dave-cli2/internal/config"
)

func GetSessionID() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home dir: %w", err)
	}
	data, err := os.ReadFile(filepath.Join(homeDir, config.SessionFilePath))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("read session file: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

func SaveSessionID(sessionID string) error {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("get home dir: %w", err)
	}
	sessionDir := filepath.Join(homeDir, ".dave")
	if err := os.MkdirAll(sessionDir, 0755); err != nil {
		return fmt.Errorf("create session dir: %w", err)
	}
	if err := os.WriteFile(filepath.Join(homeDir, config.SessionFilePath), []byte(sessionID), 0600); err != nil {
		return fmt.Errorf("write session file: %w", err)
	}
	return nil
}
