package osudetect

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClassifyExecutable(t *testing.T) {
	lazerDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(lazerDir, "osu.Game.dll"), []byte("dll"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ClassifyExecutable(filepath.Join(lazerDir, "osu!.exe")); got != VersionLazer {
		t.Fatalf("expected lazer when osu.Game.dll exists, got %s", got)
	}

	if got := ClassifyExecutable(`C:\Users\Test\AppData\Local\osulazer\current\osu!.exe`); got != VersionLazer {
		t.Fatalf("expected lazer for osulazer path, got %s", got)
	}

	stableDir := t.TempDir()
	if got := ClassifyExecutable(filepath.Join(stableDir, "osu!.exe")); got != VersionStable {
		t.Fatalf("expected stable, got %s", got)
	}
}
