//go:build !darwin

package main

import "github.com/wailsapp/wails/v2/pkg/options"

// platformOptions: Windows/Linux keep the frameless window with the app-drawn title bar.
func platformOptions(*options.App) {}
