package downloader

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"laplace-chat-osu/internal/parser"
)

type BeatmapsetInfo struct {
	BeatmapsetID int64
	Title        string
	Artist       string
	Creator      string
}

type DownloadStatus string

const (
	StatusDownloaded    DownloadStatus = "downloaded"
	StatusAlreadyExists DownloadStatus = "already_exists"
)

type DownloadResult struct {
	Status       DownloadStatus
	BeatmapsetID int64
	FilePath     string
	Mirror       string
	Info         BeatmapsetInfo
}

type Options struct {
	DownloadDir string
	// TempDir is where temporary .tmp files are written during download before moving to DownloadDir.
	// Defaults to "./downloads".
	TempDir  string
	NoVideo  bool
	AutoOpen bool
	// OsuExePath is the full path to the currently running osu!.exe (Stable or lazer).
	// When AutoOpen is true, the .osz file is passed directly to this executable
	// instead of using the system default file association.
	OsuExePath string
}

type Downloader struct {
	Client   *http.Client
	OpenFn   func(filePath string) error
	ImportFn func(exePath, filePath string) error
}

func New() *Downloader {
	return &Downloader{
		Client: &http.Client{Timeout: 120 * time.Second},
	}
}

type sayobotResponse struct {
	Status int `json:"status"`
	Data   *struct {
		SID     int64  `json:"sid"`
		Title   string `json:"title"`
		Artist  string `json:"artist"`
		Creator string `json:"creator"`
	} `json:"data"`
}

type osuDirectBeatmapResponse struct {
	BeatmapsetID int64 `json:"beatmapset_id"`
}

var (
	illegalFilenameRe = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)
	multiSpaceRe      = regexp.MustCompile(`\s+`)
)

func SanitizeFilename(name string) string {
	cleaned := illegalFilenameRe.ReplaceAllString(name, "_")
	cleaned = multiSpaceRe.ReplaceAllString(cleaned, " ")
	return strings.TrimSpace(cleaned)
}

func ParseContentDispositionFilename(header string) string {
	if header == "" {
		return ""
	}
	_, params, err := mime.ParseMediaType(header)
	if err == nil {
		if fn := strings.TrimSpace(params["filename"]); fn != "" {
			return fn
		}
	}
	// Fallback for non-standard headers
	lower := strings.ToLower(header)
	if idx := strings.Index(lower, "filename*="); idx != -1 {
		part := header[idx+len("filename*="):]
		if semi := strings.IndexByte(part, ';'); semi != -1 {
			part = part[:semi]
		}
		part = strings.TrimSpace(strings.Trim(part, `"`))
		if strings.HasPrefix(strings.ToLower(part), "utf-8''") {
			if decoded, err := url.PathUnescape(part[7:]); err == nil {
				return decoded
			}
		}
	}
	if idx := strings.Index(lower, "filename="); idx != -1 {
		part := header[idx+len("filename="):]
		if semi := strings.IndexByte(part, ';'); semi != -1 {
			part = part[:semi]
		}
		return strings.TrimSpace(strings.Trim(part, `"`))
	}
	return ""
}

func isZipBytes(b []byte) bool {
	return len(b) >= 4 && b[0] == 0x50 && b[1] == 0x4b && b[2] == 0x03 && b[3] == 0x04
}

func (d *Downloader) fetchJSON(ctx context.Context, targetURL string, out any) bool {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "laplace-chat-osu/1.0")

	resp, err := d.httpClient().Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false
	}
	return json.NewDecoder(resp.Body).Decode(out) == nil
}

func (d *Downloader) httpClient() *http.Client {
	if d.Client != nil {
		return d.Client
	}
	return http.DefaultClient
}

func (d *Downloader) ResolveBeatmapset(ctx context.Context, ref parser.BeatmapRef) (*BeatmapsetInfo, error) {
	if ref.BeatmapsetID > 0 {
		var sayo sayobotResponse
		_ = d.fetchJSON(ctx, fmt.Sprintf("https://api.sayobot.cn/v2/beatmapinfo?K=%d&T=0", ref.BeatmapsetID), &sayo)
		info := &BeatmapsetInfo{BeatmapsetID: ref.BeatmapsetID}
		if sayo.Data != nil {
			info.Title = sayo.Data.Title
			info.Artist = sayo.Data.Artist
			info.Creator = sayo.Data.Creator
		}
		return info, nil
	}

	if ref.BeatmapID <= 0 {
		return nil, errors.New("missing beatmap ID")
	}

	var sayo sayobotResponse
	if d.fetchJSON(ctx, fmt.Sprintf("https://api.sayobot.cn/v2/beatmapinfo?K=%d&T=1", ref.BeatmapID), &sayo) &&
		sayo.Data != nil && sayo.Data.SID > 0 {
		return &BeatmapsetInfo{
			BeatmapsetID: sayo.Data.SID,
			Title:        sayo.Data.Title,
			Artist:       sayo.Data.Artist,
			Creator:      sayo.Data.Creator,
		}, nil
	}

	var direct osuDirectBeatmapResponse
	if d.fetchJSON(ctx, fmt.Sprintf("https://osu.direct/api/v2/b/%d", ref.BeatmapID), &direct) &&
		direct.BeatmapsetID > 0 {
		return &BeatmapsetInfo{BeatmapsetID: direct.BeatmapsetID}, nil
	}

	if ref.AllowSetFallback {
		var sayoSet sayobotResponse
		if d.fetchJSON(ctx, fmt.Sprintf("https://api.sayobot.cn/v2/beatmapinfo?K=%d&T=0", ref.BeatmapID), &sayoSet) &&
			sayoSet.Data != nil && sayoSet.Data.SID > 0 {
			return &BeatmapsetInfo{
				BeatmapsetID: sayoSet.Data.SID,
				Title:        sayoSet.Data.Title,
				Artist:       sayoSet.Data.Artist,
				Creator:      sayoSet.Data.Creator,
			}, nil
		}
	}

	return nil, fmt.Errorf("could not resolve beatmapset for %q", ref.Raw)
}

func findExistingOsz(downloadDir string, beatmapsetID int64) string {
	entries, err := os.ReadDir(downloadDir)
	if err != nil {
		return ""
	}
	prefix := fmt.Sprintf("%d ", beatmapsetID)
	exact := fmt.Sprintf("%d.osz", beatmapsetID)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(strings.ToLower(name), ".osz") &&
			(name == exact || strings.HasPrefix(name, prefix)) {
			return filepath.Join(downloadDir, name)
		}
	}
	return ""
}

func buildFallbackFilename(info BeatmapsetInfo) string {
	if info.Artist != "" && info.Title != "" {
		return SanitizeFilename(fmt.Sprintf("%d %s - %s.osz", info.BeatmapsetID, info.Artist, info.Title))
	}
	return fmt.Sprintf("%d.osz", info.BeatmapsetID)
}

func DefaultOpenFile(filePath string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", filePath)
	case "darwin":
		cmd = exec.Command("open", filePath)
	default:
		cmd = exec.Command("xdg-open", filePath)
	}
	return cmd.Start()
}

// ImportBeatmapWithExe imports an .osz file directly into the specified osu! executable
// (Stable or lazer), avoiding the OS default .osz file association.
func ImportBeatmapWithExe(exePath, filePath string) error {
	exePath = strings.TrimSpace(exePath)
	if exePath == "" || !filepath.IsAbs(exePath) {
		return errors.New("valid osu! executable path is required to import beatmap")
	}
	cmd := exec.Command(exePath, filePath)
	cmd.Dir = filepath.Dir(exePath)
	return cmd.Start()
}

func (d *Downloader) importBeatmap(opts Options, filePath string) error {
	if strings.TrimSpace(opts.OsuExePath) != "" {
		if d.ImportFn != nil {
			return d.ImportFn(opts.OsuExePath, filePath)
		}
		return ImportBeatmapWithExe(opts.OsuExePath, filePath)
	}
	if d.OpenFn != nil {
		return d.OpenFn(filePath)
	}
	return errors.New("osu! executable path not detected; refusing to use system default opener")
}

func (d *Downloader) DownloadBeatmapset(ctx context.Context, info BeatmapsetInfo, opts Options) (*DownloadResult, error) {
	if err := os.MkdirAll(opts.DownloadDir, 0o755); err != nil {
		return nil, fmt.Errorf("create download dir: %w", err)
	}

	if existing := findExistingOsz(opts.DownloadDir, info.BeatmapsetID); existing != "" {
		if opts.AutoOpen {
			if err := d.importBeatmap(opts, existing); err != nil {
				return &DownloadResult{
					Status:       StatusAlreadyExists,
					BeatmapsetID: info.BeatmapsetID,
					FilePath:     existing,
					Info:         info,
				}, fmt.Errorf("beatmap exists at %s, but failed to import: %w", existing, err)
			}
		}
		return &DownloadResult{
			Status:       StatusAlreadyExists,
			BeatmapsetID: info.BeatmapsetID,
			FilePath:     existing,
			Info:         info,
		}, nil
	}

	sayoType := "full"
	neriQuery := ""
	if opts.NoVideo {
		sayoType = "novideo"
		neriQuery = "?nv=1"
	}

	mirrors := []struct {
		name string
		url  string
	}{
		{"Sayobot", fmt.Sprintf("https://dl.sayobot.cn/beatmaps/download/%s/%d", sayoType, info.BeatmapsetID)},
		{"Nerinyan", fmt.Sprintf("https://api.nerinyan.moe/d/%d%s", info.BeatmapsetID, neriQuery)},
		{"osu.direct", fmt.Sprintf("https://osu.direct/api/d/%d", info.BeatmapsetID)},
	}

	var errs []string
	for _, m := range mirrors {
		filePath, err := d.tryMirror(ctx, m.url, info, opts)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", m.name, err))
			continue
		}
		if opts.AutoOpen {
			if err := d.importBeatmap(opts, filePath); err != nil {
				return &DownloadResult{
					Status:       StatusDownloaded,
					BeatmapsetID: info.BeatmapsetID,
					FilePath:     filePath,
					Mirror:       m.name,
					Info:         info,
				}, fmt.Errorf("downloaded to %s, but failed to import: %w", filePath, err)
			}
		}
		return &DownloadResult{
			Status:       StatusDownloaded,
			BeatmapsetID: info.BeatmapsetID,
			FilePath:     filePath,
			Mirror:       m.name,
			Info:         info,
		}, nil
	}

	return nil, fmt.Errorf("failed to download beatmapset %d from all mirrors (%s)", info.BeatmapsetID, strings.Join(errs, "; "))
}

func (d *Downloader) tryMirror(ctx context.Context, mirrorURL string, info BeatmapsetInfo, opts Options) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mirrorURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "laplace-chat-osu/1.0")

	resp, err := d.httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if !isZipBytes(data) && !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return "", errors.New("response is not a valid .osz archive")
	}

	fileName := ParseContentDispositionFilename(resp.Header.Get("Content-Disposition"))
	if fileName != "" {
		fileName = SanitizeFilename(fileName)
	} else {
		fileName = buildFallbackFilename(info)
	}
	if !strings.HasSuffix(strings.ToLower(fileName), ".osz") {
		fileName += ".osz"
	}

	tempDir := strings.TrimSpace(opts.TempDir)
	if tempDir == "" {
		tempDir = "./downloads"
	}
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		return "", fmt.Errorf("create temp download dir: %w", err)
	}

	filePath := filepath.Join(opts.DownloadDir, fileName)
	tmpPath := filepath.Join(tempDir, fileName+".tmp")
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return "", err
	}
	if err := moveFile(tmpPath, filePath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return filePath, nil
}

func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		_ = in.Close()
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = in.Close()
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	_ = in.Close()
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return os.Remove(src)
}
