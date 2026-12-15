package settings

import (
	"os"
	"path/filepath"
)

// Owned by Task 6 (Load, Save, Touch). DefaultPath is final.

// DefaultPath is %APPDATA%\SourceHub\settings.json (os.UserConfigDir elsewhere).
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "SourceHub", "settings.json")
}
