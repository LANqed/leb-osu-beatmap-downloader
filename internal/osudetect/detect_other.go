//go:build !windows

package osudetect

import (
	"path/filepath"
	"strings"
)

func Detect(configuredSongsDir string) Status {
	var songsDir string
	if trimmed := strings.TrimSpace(configuredSongsDir); trimmed != "" {
		if abs, err := filepath.Abs(trimmed); err == nil {
			songsDir = abs
		} else {
			songsDir = trimmed
		}
	}
	return Status{
		Running:        false,
		Version:        VersionNone,
		StableSongsDir: songsDir,
	}
}
