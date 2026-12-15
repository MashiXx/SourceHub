// Package settings persists app settings as JSON in %APPDATA%\SourceHub\settings.json.
package settings

import "sourcehub/internal/vcs"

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
}
