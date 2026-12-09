package webui

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"laplace-chat-osu/internal/config"
	"laplace-chat-osu/internal/downloader"
	"laplace-chat-osu/internal/osudetect"
	"laplace-chat-osu/internal/tosu"
)

//go:embed all:dist
var distFS embed.FS

type RequestStatus string

const (
	ReqQueued        RequestStatus = "queued"
	ReqResolving     RequestStatus = "resolving"
	ReqDownloading   RequestStatus = "downloading"
	ReqDownloaded    RequestStatus = "downloaded"
	ReqAlreadyExists RequestStatus = "already_exists"
	ReqCooldown      RequestStatus = "cooldown"
	ReqFailed        RequestStatus = "failed"
)

type BeatmapRequestRecord struct {
	ID           string        `json:"id"`
	Timestamp    string        `json:"timestamp"`
	Username     string        `json:"username"`
	Origin       int64         `json:"origin"`
	Raw          string        `json:"raw"`
	BeatmapID    int64         `json:"beatmapId,omitempty"`
	BeatmapsetID int64         `json:"beatmapsetId,omitempty"`
	Artist       string        `json:"artist,omitempty"`
	Title        string        `json:"title,omitempty"`
	Mirror       string        `json:"mirror,omitempty"`
	FilePath     string        `json:"filePath,omitempty"`
	Status       RequestStatus `json:"status"`
	Played       bool          `json:"played,omitempty"`
	Error        string        `json:"error,omitempty"`
}

type AppStateDTO struct {
	BridgeStatus     string                 `json:"bridgeStatus"`
	ClientID         string                 `json:"clientId,omitempty"`
	OsuStatus        osudetect.Status       `json:"osuStatus"`
	TosuStatus       tosu.State             `json:"tosuStatus"`
	PlayingRequestID string                 `json:"playingRequestId,omitempty"`
	Config           config.DTO             `json:"config"`
	Requests         []BeatmapRequestRecord `json:"requests"`
}

type wsEnvelope struct {
	Type             string                `json:"type"`
	State            *AppStateDTO          `json:"state,omitempty"`
	BridgeStatus     string                `json:"bridgeStatus,omitempty"`
	ClientID         string                `json:"clientId,omitempty"`
	OsuStatus        *osudetect.Status     `json:"osuStatus,omitempty"`
	TosuStatus       *tosu.State           `json:"tosuStatus,omitempty"`
	PlayingRequestID string                `json:"playingRequestId,omitempty"`
	Request          *BeatmapRequestRecord `json:"request,omitempty"`
}

type Hooks struct {
	OnConfigUpdate func(newCfg config.Config)
	OnTestRequest  func(message string)
	OnReconnect    func()
}

const maxHistoryRecords = 500

type Server struct {
	mu               sync.RWMutex
	bridgeStatus     string
	clientID         string
	osuStatus        osudetect.Status
	tosuStatus       tosu.State
	playingRequestID string
	cfg              config.Config
	requests         []BeatmapRequestRecord
	hooks            Hooks

	historyMu sync.Mutex

	wsMu    sync.Mutex
	clients map[*websocket.Conn]struct{}
}

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func NewServer(cfg config.Config, hooks Hooks) *Server {
	s := &Server{
		bridgeStatus: "disconnected",
		cfg:          cfg,
		requests:     make([]BeatmapRequestRecord, 0, 32),
		hooks:        hooks,
		clients:      make(map[*websocket.Conn]struct{}),
	}
	s.loadHistory()
	return s
}

func (s *Server) loadHistory() {
	path := strings.TrimSpace(s.cfg.HistoryFile)
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var loaded []BeatmapRequestRecord
	if err := json.Unmarshal(data, &loaded); err != nil {
		log.Printf("[webui] Failed to parse history file %s: %v", path, err)
		return
	}
	if len(loaded) > maxHistoryRecords {
		loaded = loaded[:maxHistoryRecords]
	}
	dirty := false
	for i := range loaded {
		switch loaded[i].Status {
		case ReqQueued, ReqResolving, ReqDownloading:
			loaded[i].Status = ReqFailed
			if loaded[i].Error == "" {
				loaded[i].Error = "上次运行中断"
			}
			dirty = true
		}
	}
	s.requests = loaded
	log.Printf("[webui] Loaded %d beatmap request record(s) from %s", len(loaded), path)
	if dirty {
		s.saveHistorySnapshot(path, loaded)
	}
}

func (s *Server) saveHistorySnapshot(path string, records []BeatmapRequestRecord) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	s.historyMu.Lock()
	defer s.historyMu.Unlock()

	if dir := filepath.Dir(path); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		log.Printf("[webui] Failed to marshal history: %v", err)
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		log.Printf("[webui] Failed to write history temp file: %v", err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		log.Printf("[webui] Failed to commit history file: %v", err)
	}
}

func (s *Server) ClearHistory() {
	s.mu.Lock()
	s.requests = make([]BeatmapRequestRecord, 0, 32)
	historyPath := s.cfg.HistoryFile
	s.mu.Unlock()

	s.saveHistorySnapshot(historyPath, []BeatmapRequestRecord{})
	snap := s.snapshot()
	s.broadcast(wsEnvelope{Type: "state", State: &snap})
}

func (s *Server) SetRequestPlayed(id string, played bool) bool {
	s.mu.Lock()
	idx := -1
	for i := range s.requests {
		if s.requests[i].ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		s.mu.Unlock()
		return false
	}
	s.requests[idx].Played = played
	updated := s.requests[idx]
	historyPath := s.cfg.HistoryFile
	snapshot := make([]BeatmapRequestRecord, len(s.requests))
	copy(snapshot, s.requests)
	s.mu.Unlock()

	s.saveHistorySnapshot(historyPath, snapshot)
	s.broadcast(wsEnvelope{
		Type:    "request_upsert",
		Request: &updated,
	})
	return true
}

func (s *Server) MarkAllPlayed() {
	s.mu.Lock()
	changed := false
	for i := range s.requests {
		if !s.requests[i].Played && s.requests[i].Status != ReqFailed && s.requests[i].Status != ReqCooldown {
			s.requests[i].Played = true
			changed = true
		}
	}
	historyPath := s.cfg.HistoryFile
	snapshot := make([]BeatmapRequestRecord, len(s.requests))
	copy(snapshot, s.requests)
	s.mu.Unlock()

	if !changed {
		return
	}
	s.saveHistorySnapshot(historyPath, snapshot)
	snap := s.snapshot()
	s.broadcast(wsEnvelope{Type: "state", State: &snap})
}

func (s *Server) SetBridgeStatus(status, clientID string) {
	s.mu.Lock()
	s.bridgeStatus = status
	if clientID != "" {
		s.clientID = clientID
	}
	s.mu.Unlock()

	s.broadcast(wsEnvelope{
		Type:         "bridge_status",
		BridgeStatus: status,
		ClientID:     clientID,
	})
}

func (s *Server) SetOsuStatus(status osudetect.Status) {
	s.mu.Lock()
	changed := s.osuStatus != status
	s.osuStatus = status
	s.mu.Unlock()
	if !changed {
		return
	}
	copyStatus := status
	s.broadcast(wsEnvelope{
		Type:      "osu_status",
		OsuStatus: &copyStatus,
	})
}

func (s *Server) SetTosuState(status tosu.State, playingReqID string) {
	s.mu.Lock()
	changed := s.tosuStatus != status || s.playingRequestID != playingReqID
	s.tosuStatus = status
	s.playingRequestID = playingReqID
	s.mu.Unlock()
	if !changed {
		return
	}
	copyStatus := status
	s.broadcast(wsEnvelope{
		Type:             "tosu_status",
		TosuStatus:       &copyStatus,
		PlayingRequestID: playingReqID,
	})
}

// UnplayedQueueCandidates returns active unplayed requests in FIFO order (oldest first).
func (s *Server) UnplayedQueueCandidates() []tosu.QueueCandidate {
	s.mu.RLock()
	defer s.mu.RUnlock()

	candidates := make([]tosu.QueueCandidate, 0, len(s.requests))
	for i := len(s.requests) - 1; i >= 0; i-- {
		r := s.requests[i]
		if r.Played || r.Status == ReqFailed || r.Status == ReqCooldown {
			continue
		}
		candidates = append(candidates, tosu.QueueCandidate{
			ID:           r.ID,
			BeatmapsetID: r.BeatmapsetID,
			BeatmapID:    r.BeatmapID,
			Artist:       r.Artist,
			Title:        r.Title,
		})
	}
	return candidates
}

func (s *Server) UpsertRequest(rec BeatmapRequestRecord) {
	s.mu.Lock()
	found := false
	for i := range s.requests {
		if s.requests[i].ID == rec.ID {
			if s.requests[i].Played {
				rec.Played = true
			}
			s.requests[i] = rec
			found = true
			break
		}
	}
	if !found {
		s.requests = append([]BeatmapRequestRecord{rec}, s.requests...)
		if len(s.requests) > maxHistoryRecords {
			s.requests = s.requests[:maxHistoryRecords]
		}
	}
	historyPath := s.cfg.HistoryFile
	snapshot := make([]BeatmapRequestRecord, len(s.requests))
	copy(snapshot, s.requests)
	s.mu.Unlock()

	s.saveHistorySnapshot(historyPath, snapshot)

	copyRec := rec
	s.broadcast(wsEnvelope{
		Type:    "request_upsert",
		Request: &copyRec,
	})
}

func (s *Server) snapshot() AppStateDTO {
	s.mu.RLock()
	defer s.mu.RUnlock()

	reqs := make([]BeatmapRequestRecord, len(s.requests))
	copy(reqs, s.requests)

	return AppStateDTO{
		BridgeStatus:     s.bridgeStatus,
		ClientID:         s.clientID,
		OsuStatus:        s.osuStatus,
		TosuStatus:       s.tosuStatus,
		PlayingRequestID: s.playingRequestID,
		Config:           s.cfg.ToDTO(),
		Requests:         reqs,
	}
}

func (s *Server) broadcast(env wsEnvelope) {
	data, err := json.Marshal(env)
	if err != nil {
		return
	}

	s.wsMu.Lock()
	defer s.wsMu.Unlock()
	for conn := range s.clients {
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
			_ = conn.Close()
			delete(s.clients, conn)
		}
	}
}

func (s *Server) newMux() (*http.ServeMux, error) {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return nil, err
	}
	fileServer := http.FileServer(http.FS(sub))

	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", s.handleState)
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/open", s.handleOpen)
	mux.HandleFunc("/api/test-request", s.handleTestRequest)
	mux.HandleFunc("/api/reconnect", s.handleReconnect)
	mux.HandleFunc("/api/history/clear", s.handleClearHistory)
	mux.HandleFunc("/api/requests/played", s.handleSetPlayed)
	mux.HandleFunc("/api/queue/clear", s.handleClearQueue)
	mux.HandleFunc("/api/ws", s.handleWS)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		cleanPath := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(r.URL.Path)), "/")
		if cleanPath == "" || cleanPath == "." {
			fileServer.ServeHTTP(w, r)
			return
		}
		if f, err := sub.Open(cleanPath); err == nil {
			_ = f.Close()
			fileServer.ServeHTTP(w, r)
			return
		}
		// SPA fallback so routes like /overlay serve index.html
		indexData, err := fs.ReadFile(sub, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexData)
	})
	return mux, nil
}

func (s *Server) Start(ctx context.Context, port int) error {
	mux, err := s.newMux()
	if err != nil {
		return err
	}

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	srv := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("[webui] Listening on http://%s (OBS overlay: http://%s/overlay)", addr, addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, s.snapshot())
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var dto config.DTO
	if err := json.NewDecoder(r.Body).Decode(&dto); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	updated := config.FromDTO(dto, s.cfg)
	s.cfg = updated
	s.mu.Unlock()

	if err := config.SaveDotEnv(".env", updated); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if s.hooks.OnConfigUpdate != nil {
		s.hooks.OnConfigUpdate(updated)
	}
	snap := s.snapshot()
	s.broadcast(wsEnvelope{Type: "state", State: &snap})
	writeJSON(w, snap)
}

func (s *Server) handleOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		FilePath string `json:"filePath"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	s.mu.RLock()
	downloadDir := s.cfg.DownloadDir
	osuSongsDir := s.cfg.OsuSongsDir
	s.mu.RUnlock()

	target := strings.TrimSpace(body.FilePath)
	if target == "" {
		_ = os.MkdirAll(downloadDir, 0o755)
		if err := downloader.DefaultOpenFile(downloadDir); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	absTarget, err := filepath.Abs(target)
	if err != nil || !strings.HasSuffix(strings.ToLower(absTarget), ".osz") {
		http.Error(w, "invalid file path", http.StatusBadRequest)
		return
	}

	osuStatus := osudetect.Detect(osuSongsDir)
	s.SetOsuStatus(osuStatus)
	if !osuStatus.Running || !filepath.IsAbs(osuStatus.ExePath) {
		http.Error(w, "当前未检测到运行中的 osu!，请先启动 Stable 或 lazer 后再导入（不使用系统默认打开方式）", http.StatusConflict)
		return
	}

	if err := downloader.ImportBeatmapWithExe(osuStatus.ExePath, absTarget); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTestRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(body.Message) == "" {
		http.Error(w, "message is required", http.StatusBadRequest)
		return
	}
	if s.hooks.OnTestRequest != nil {
		s.hooks.OnTestRequest(body.Message)
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) handleReconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.hooks.OnReconnect != nil {
		s.hooks.OnReconnect()
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) handleClearHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.ClearHistory()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSetPlayed(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		ID     string `json:"id"`
		Played bool   `json:"played"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(body.ID) == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}
	if !s.SetRequestPlayed(body.ID, body.Played) {
		http.Error(w, "request not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleClearQueue(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.MarkAllPlayed()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	s.wsMu.Lock()
	s.clients[conn] = struct{}{}
	s.wsMu.Unlock()

	snap := s.snapshot()
	if data, err := json.Marshal(wsEnvelope{Type: "state", State: &snap}); err == nil {
		_ = conn.WriteMessage(websocket.TextMessage, data)
	}

	go func() {
		defer func() {
			s.wsMu.Lock()
			delete(s.clients, conn)
			s.wsMu.Unlock()
			_ = conn.Close()
		}()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
