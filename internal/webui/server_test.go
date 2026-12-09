package webui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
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
	if snap.Requests[1].ID != "req-1" || snap.Requests[1].Status != ReqDownloaded || snap.Requests[1].Played {
		t.Fatalf("expected unplayed downloaded record preserved, got %#v", snap.Requests[1])
	}

	// Mark req-1 as played and confirm persistence across restart.
	if !reloaded.SetRequestPlayed("req-1", true) {
		t.Fatalf("expected SetRequestPlayed to find req-1")
	}
	reloaded2 := NewServer(cfg, Hooks{})
	if !reloaded2.snapshot().Requests[1].Played {
		t.Fatalf("expected Played=true to persist across restart")
	}

	reloaded2.ClearHistory()
	afterClear := NewServer(cfg, Hooks{})
	if len(afterClear.snapshot().Requests) != 0 {
		t.Fatalf("expected empty history after clear, got %d", len(afterClear.snapshot().Requests))
	}
}

func TestOverlaySPAFallback(t *testing.T) {
	srv := NewServer(config.Config{}, Hooks{})
	mux, err := srv.newMux()
	if err != nil {
		t.Fatalf("newMux failed: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/overlay?limit=5", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for /overlay, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "<div id=\"root\">") {
		t.Fatalf("expected index.html content for /overlay, got %q", rec.Body.String())
	}
}
