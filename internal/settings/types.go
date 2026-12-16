// Package settings persists app settings as JSON in %APPDATA%\SourceHub\settings.json.
package settings

import (
	"encoding/json"

	"sourcehub/internal/vcs"
)

type RecentRepo struct {
	Path     string   `json:"path"`
	Name     string   `json:"name"`
	Kind     vcs.Kind `json:"kind"`
	OpenedAt int64    `json:"openedAt"`
}

type Settings struct {
	Recent     []RecentRepo        `json:"recent"`
	OpenTabs   []string            `json:"openTabs"`
	KindChoice map[string]vcs.Kind `json:"kindChoice"`
	Theme      string              `json:"theme"`    // "system" | "dark" | "light"
	Language   string              `json:"language"` // "vi" | "en"
	// GitHubLogin is the account shown as "connected as …" (never a token: the
	// token lives in the user's git credential helper). GitHubSSH remembers the
	// HTTPS/SSH choice of the clone list.
	GitHubLogin string `json:"githubLogin"`
	GitHubSSH   bool   `json:"githubSSH"`
	// ExplorerPrefs holds the project explorer's per-repo preferences (filters,
	// sort, column widths), keyed by repo id. The JSON is owned by the UI; the
	// app only checks that it is a small JSON object.
	ExplorerPrefs map[string]json.RawMessage `json:"explorerPrefs"`
}
