package downloader

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"laplace-chat-osu/internal/parser"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestHelpers(t *testing.T) {
	if got := SanitizeFilename("2041750 MORE: MORE/JUMP!?.osz"); got != "2041750 MORE_ MORE_JUMP!_.osz" {
		t.Fatalf("unexpected sanitized filename: %q", got)
	}

	cd := `attachment; filename="2041750 MORE MORE JUMP! - Momoiro no Kagi.osz"`
	if got := ParseContentDispositionFilename(cd); got != "2041750 MORE MORE JUMP! - Momoiro no Kagi.osz" {
		t.Fatalf("unexpected parsed filename: %q", got)
	}
}

func TestResolveBeatmapsetFallback(t *testing.T) {
	dl := &Downloader{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.Contains(req.URL.Host, "sayobot.cn") {
					return &http.Response{
						StatusCode: http.StatusNotFound,
						Body:       io.NopCloser(strings.NewReader(`{}`)),
						Header:     make(http.Header),
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`{"beatmapset_id":2041750}`)),
					Header:     make(http.Header),
				}, nil
			}),
		},
	}

	info, err := dl.ResolveBeatmapset(context.Background(), parser.BeatmapRef{
		Kind:      parser.KindBeatmap,
		BeatmapID: 4274117,
		Raw:       "osu.ppy.sh/b/4274117",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.BeatmapsetID != 2041750 {
		t.Fatalf("got beatmapset %d, want 2041750", info.BeatmapsetID)
	}
}

func TestDownloadBeatmapsetFallbackAndReuse(t *testing.T) {
	dir := t.TempDir()
	zipPayload := []byte{0x50, 0x4b, 0x03, 0x04, 0x14, 0x00}
	var opened []string

	dl := &Downloader{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.Contains(req.URL.Host, "sayobot.cn") {
					return &http.Response{
						StatusCode: http.StatusBadGateway,
						Body:       io.NopCloser(strings.NewReader("down")),
						Header:     make(http.Header),
					}, nil
				}
				h := make(http.Header)
				h.Set("Content-Disposition", `attachment; filename="2041750 MORE MORE JUMP! - Momoiro no Kagi.osz"`)
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewReader(zipPayload)),
					Header:     h,
				}, nil
			}),
		},
		OpenFn: func(path string) error {
			opened = append(opened, path)
			return nil
		},
	}

	res, err := dl.DownloadBeatmapset(context.Background(), BeatmapsetInfo{BeatmapsetID: 2041750}, Options{
		DownloadDir: dir,
		TempDir:     dir,
		AutoOpen:    true,
	})
	if err != nil {
		t.Fatalf("unexpected download error: %v", err)
	}
	if res.Status != StatusDownloaded || res.Mirror != "Nerinyan" {
		t.Fatalf("unexpected result: %#v", res)
	}
	data, err := os.ReadFile(res.FilePath)
	if err != nil || !bytes.Equal(data, zipPayload) {
		t.Fatalf("downloaded file mismatch: err=%v len=%d", err, len(data))
	}

	res2, err := dl.DownloadBeatmapset(context.Background(), BeatmapsetInfo{BeatmapsetID: 2041750}, Options{
		DownloadDir: dir,
		AutoOpen:    true,
	})
	if err != nil {
		t.Fatalf("unexpected second download error: %v", err)
	}
	if res2.Status != StatusAlreadyExists || len(opened) != 2 {
		t.Fatalf("expected reuse and 2 opens, got status=%s opened=%d", res2.Status, len(opened))
	}
}

func TestDownloadImportsDirectlyIntoDetectedOsuExe(t *testing.T) {
	dir := t.TempDir()
	zipPayload := []byte{0x50, 0x4b, 0x03, 0x04, 0x14, 0x00}
	lazerExe := `C:\Users\Test\AppData\Local\osulazer\current\osu!.exe`

	var importedExe, importedFile string
	dl := &Downloader{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				h := make(http.Header)
				h.Set("Content-Disposition", `attachment; filename="2041750 Test.osz"`)
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewReader(zipPayload)),
					Header:     h,
				}, nil
			}),
		},
		ImportFn: func(exePath, filePath string) error {
			importedExe = exePath
			importedFile = filePath
			return nil
		},
	}

	res, err := dl.DownloadBeatmapset(context.Background(), BeatmapsetInfo{BeatmapsetID: 2041750}, Options{
		DownloadDir: dir,
		TempDir:     t.TempDir(),
		AutoOpen:    true,
		OsuExePath:  lazerExe,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if importedExe != lazerExe || importedFile != res.FilePath {
		t.Fatalf("expected import via (%q, %q), got (%q, %q)", lazerExe, res.FilePath, importedExe, importedFile)
	}

	// Without OsuExePath or OpenFn, AutoOpen must refuse to fall back to OS default opener.
	dlStrict := &Downloader{Client: dl.Client}
	if _, err := dlStrict.DownloadBeatmapset(context.Background(), BeatmapsetInfo{BeatmapsetID: 2041750}, Options{
		DownloadDir: dir,
		AutoOpen:    true,
	}); err == nil {
		t.Fatalf("expected error when AutoOpen=true without OsuExePath, got nil")
	}
}
