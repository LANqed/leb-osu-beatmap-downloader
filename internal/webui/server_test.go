package webui

import (
	"path/filepath"
	"testing"

	"laplace-chat-osu/internal/config"
)

func TestHistoryPersistenceAndReload(t *testing.T) {
	dir := t.TempDir()
	historyPath := filepath.Join(dir, "history.json")
	cfg := config.Config{HistoryFile: historyPath}

	srv := NewServer(cfg, Hooks{})
	srv.UpsertRequest(BeatmapRequestRecord{
		ID:           "req-1",
		Timestamp:    "2026-12-09T13:00:00+08:00",
		Username:     "playerA",
		Origin:       12345,
		Raw:          "osu 4274117",
		BeatmapID:    4274117,
		BeatmapsetID: 2041750,
		Artist:       "MORE MORE JUMP!",
		Title:        "Momoiro no Kagi",
		Mirror:       "Sayobot",
		Status:       ReqDownloaded,
	})
	srv.UpsertRequest(BeatmapRequestRecord{
		ID:        "req-2",
		Timestamp: "2026-12-09T13:01:00+08:00",
		Username:  "playerB",
		Origin:    12345,
		Raw:       "osu.ppy.sh/b/4274117",
		Status:    ReqDownloading,
	})

	// Simulate restart: new server loads persisted records.
	reloaded := NewServer(cfg, Hooks{})
	snap := reloaded.snapshot()
	if len(snap.Requests) != 2 {
		t.Fatalf("expected 2 reloaded records, got %d", len(snap.Requests))
	}
	if snap.Requests[0].ID != "req-2" || snap.Requests[0].Status != ReqFailed {
		t.Fatalf("expected interrupted downloading record to become failed, got %#v", snap.Requests[0])
	}
	if snap.Requests[1].ID != "req-1" || snap.Requests[1].Status != ReqDownloaded {
		t.Fatalf("expected downloaded record preserved, got %#v", snap.Requests[1])
	}

	reloaded.ClearHistory()
	afterClear := NewServer(cfg, Hooks{})
	if len(afterClear.snapshot().Requests) != 0 {
		t.Fatalf("expected empty history after clear, got %d", len(afterClear.snapshot().Requests))
	}
}
