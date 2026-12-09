package tosu

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"menu": {
				"state": 2,
				"bm": {
					"id": 4274117,
					"set": 2041750,
					"metadata": {
						"artist": "MORE MORE JUMP!",
						"title": "Momoiro no Kagi",
						"difficulty": "Synaelle's Hard"
					}
				}
			}
		}`))
	}))
	defer srv.Close()

	c := NewClient()
	st := c.Fetch(context.Background(), srv.URL)
	if !st.Connected || !st.IsPlaying || st.BeatmapsetID != 2041750 || st.BeatmapID != 4274117 {
		t.Fatalf("unexpected tosu state: %#v", st)
	}
	if st.Artist != "MORE MORE JUMP!" || st.Title != "Momoiro no Kagi" {
		t.Fatalf("unexpected metadata: %#v", st)
	}
}

func TestQueueTrackerLifecycle(t *testing.T) {
	tracker := NewQueueTracker()
	tracker.MinPlayDuration = 15 * time.Second

	queue := []QueueCandidate{
		{ID: "req-1", BeatmapsetID: 2041750, BeatmapID: 4274117, Artist: "MORE MORE JUMP!", Title: "Momoiro no Kagi"},
		{ID: "req-2", BeatmapsetID: 1234567, BeatmapID: 7654321, Artist: "Artist B", Title: "Song B"},
	}

	t0 := time.Now()

	// Start playing req-1
	act := tracker.Update(t0, State{Connected: true, MenuState: MenuStatePlaying, IsPlaying: true, BeatmapsetID: 2041750}, queue)
	if act.PlayingRequestID != "req-1" || len(act.CompletedIDs) != 0 {
		t.Fatalf("expected req-1 playing, got %#v", act)
	}

	// Brief exit after 3s (e.g. accidental quit / retry) should NOT mark completed
	act = tracker.Update(t0.Add(3*time.Second), State{Connected: true, MenuState: 5, BeatmapsetID: 2041750}, queue)
	if act.PlayingRequestID != "" || len(act.CompletedIDs) != 0 {
		t.Fatalf("expected no completion on brief exit, got %#v", act)
	}

	// Start playing req-1 again, then finish at ResultScreen (state=7)
	act = tracker.Update(t0.Add(5*time.Second), State{Connected: true, MenuState: MenuStatePlaying, IsPlaying: true, BeatmapsetID: 2041750}, queue)
	if act.PlayingRequestID != "req-1" {
		t.Fatalf("expected req-1 playing again, got %#v", act)
	}
	act = tracker.Update(t0.Add(10*time.Second), State{Connected: true, MenuState: MenuStateResultScreen, BeatmapsetID: 2041750}, queue)
	if len(act.CompletedIDs) != 1 || act.CompletedIDs[0] != "req-1" {
		t.Fatalf("expected req-1 completed on ResultScreen, got %#v", act)
	}

	// Now play req-2 for 20s then return to SongSelect -> should auto-complete req-2
	queue2 := queue[1:]
	tracker.Update(t0.Add(15*time.Second), State{Connected: true, MenuState: MenuStatePlaying, IsPlaying: true, BeatmapsetID: 1234567}, queue2)
	act = tracker.Update(t0.Add(36*time.Second), State{Connected: true, MenuState: 5, BeatmapsetID: 1234567}, queue2)
	if len(act.CompletedIDs) != 1 || act.CompletedIDs[0] != "req-2" {
		t.Fatalf("expected req-2 completed after playing >= 15s, got %#v", act)
	}
}
