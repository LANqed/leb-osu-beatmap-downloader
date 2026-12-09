package tosu

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const (
	MenuStatePlaying      = 2
	MenuStateResultScreen = 7
)

type State struct {
	Connected    bool   `json:"connected"`
	MenuState    int    `json:"menuState"`
	IsPlaying    bool   `json:"isPlaying"`
	BeatmapID    int64  `json:"beatmapId,omitempty"`
	BeatmapsetID int64  `json:"beatmapsetId,omitempty"`
	Artist       string `json:"artist,omitempty"`
	Title        string `json:"title,omitempty"`
	Difficulty   string `json:"difficulty,omitempty"`
}

type rawPayload struct {
	Menu struct {
		State int `json:"state"`
		BM    struct {
			ID       int64 `json:"id"`
			Set      int64 `json:"set"`
			Metadata struct {
				Artist     string `json:"artist"`
				Title      string `json:"title"`
				Difficulty string `json:"difficulty"`
			} `json:"metadata"`
		} `json:"bm"`
	} `json:"menu"`
}

type Client struct {
	HTTP *http.Client
}

func NewClient() *Client {
	return &Client{
		HTTP: &http.Client{Timeout: 800 * time.Millisecond},
	}
}

// Fetch queries tosu's /json endpoint (e.g. http://127.0.0.1:24050/json).
// When unreachable or disabled, it returns State{Connected: false}.
func (c *Client) Fetch(ctx context.Context, endpoint string) State {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return State{Connected: false}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return State{Connected: false}
	}

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 800 * time.Millisecond}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return State{Connected: false}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return State{Connected: false}
	}

	var raw rawPayload
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return State{Connected: false}
	}

	return State{
		Connected:    true,
		MenuState:    raw.Menu.State,
		IsPlaying:    raw.Menu.State == MenuStatePlaying,
		BeatmapID:    raw.Menu.BM.ID,
		BeatmapsetID: raw.Menu.BM.Set,
		Artist:       strings.TrimSpace(raw.Menu.BM.Metadata.Artist),
		Title:        strings.TrimSpace(raw.Menu.BM.Metadata.Title),
		Difficulty:   strings.TrimSpace(raw.Menu.BM.Metadata.Difficulty),
	}
}

// MatchesBeatmap reports whether the tosu state matches a queued beatmap request.
func (s State) MatchesBeatmap(beatmapsetID, beatmapID int64, artist, title string) bool {
	if !s.Connected {
		return false
	}
	if beatmapsetID > 0 && s.BeatmapsetID > 0 && beatmapsetID == s.BeatmapsetID {
		return true
	}
	if beatmapID > 0 && s.BeatmapID > 0 && beatmapID == s.BeatmapID {
		return true
	}
	if artist != "" && title != "" && s.Artist != "" && s.Title != "" {
		return strings.EqualFold(strings.TrimSpace(artist), s.Artist) &&
			strings.EqualFold(strings.TrimSpace(title), s.Title)
	}
	return false
}

// QueueTracker observes tosu State transitions and determines which queued request
// is currently being played and when a played request should be marked complete.
type QueueTracker struct {
	MinPlayDuration time.Duration

	activeReqID  string
	activeSetID  int64
	activeMapID  int64
	activeArtist string
	activeTitle  string
	startedAt    time.Time
}

func NewQueueTracker() *QueueTracker {
	return &QueueTracker{
		MinPlayDuration: 15 * time.Second,
	}
}

type QueueCandidate struct {
	ID           string
	BeatmapsetID int64
	BeatmapID    int64
	Artist       string
	Title        string
}

type TrackerAction struct {
	PlayingRequestID string
	CompletedIDs     []string
}

// Update advances the tracker with the latest tosu state and unplayed queue candidates (FIFO order).
func (t *QueueTracker) Update(now time.Time, st State, candidates []QueueCandidate) TrackerAction {
	var action TrackerAction
	minPlay := t.MinPlayDuration
	if minPlay <= 0 {
		minPlay = 15 * time.Second
	}

	if !st.Connected {
		// If tosu disconnects while a map was played long enough, don't abruptly drop it;
		// just clear live playing highlight.
		return action
	}

	// Find first matching candidate in the current unplayed queue.
	var matched *QueueCandidate
	for i := range candidates {
		c := candidates[i]
		if st.MatchesBeatmap(c.BeatmapsetID, c.BeatmapID, c.Artist, c.Title) {
			matched = &c
			break
		}
	}

	switch st.MenuState {
	case MenuStatePlaying:
		// If we were tracking a different queued request and the player started a new map,
		// mark the previous queued request as completed.
		if t.activeReqID != "" && !st.MatchesBeatmap(t.activeSetID, t.activeMapID, t.activeArtist, t.activeTitle) {
			action.CompletedIDs = append(action.CompletedIDs, t.activeReqID)
			t.reset()
		}

		if matched != nil {
			if t.activeReqID != matched.ID {
				t.activeReqID = matched.ID
				t.activeSetID = matched.BeatmapsetID
				t.activeMapID = matched.BeatmapID
				t.activeArtist = matched.Artist
				t.activeTitle = matched.Title
				t.startedAt = now
			}
			action.PlayingRequestID = t.activeReqID
		}

	case MenuStateResultScreen:
		// Result screen guarantees the player finished the map.
		if t.activeReqID != "" {
			action.CompletedIDs = append(action.CompletedIDs, t.activeReqID)
			t.reset()
		} else if matched != nil {
			action.CompletedIDs = append(action.CompletedIDs, matched.ID)
		}

	default:
		// Player exited gameplay to SongSelect / MainMenu / etc.
		if t.activeReqID != "" {
			if now.Sub(t.startedAt) >= minPlay {
				action.CompletedIDs = append(action.CompletedIDs, t.activeReqID)
			}
			t.reset()
		}
	}

	return action
}

func (t *QueueTracker) reset() {
	t.activeReqID = ""
	t.activeSetID = 0
	t.activeMapID = 0
	t.activeArtist = ""
	t.activeTitle = ""
	t.startedAt = time.Time{}
}
