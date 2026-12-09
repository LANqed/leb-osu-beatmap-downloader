package osudetect

import (
	"os"
	"path/filepath"
	"strings"
)

type Version string

const (
	VersionNone    Version = "none"
	VersionStable  Version = "stable"
	VersionLazer   Version = "lazer"
	VersionUnknown Version = "unknown"
)

type Status struct {
	Running        bool    `json:"running"`
	Version        Version `json:"version"`
	ExePath        string  `json:"exePath,omitempty"`
	StableSongsDir string  `json:"stableSongsDir,omitempty"`
}

// ClassifyExecutable determines whether an osu!.exe path belongs to osu!lazer or osu! Stable.
func ClassifyExecutable(exePath string) Version {
	if exePath == "" {
		return VersionUnknown
	}
	lower := strings.ToLower(exePath)
	if strings.Contains(lower, "osulazer") {
		return VersionLazer
	}
	dir := filepath.Dir(exePath)
	if _, err := os.Stat(filepath.Join(dir, "osu.Game.dll")); err == nil {
		return VersionLazer
	}
	return VersionStable
}
