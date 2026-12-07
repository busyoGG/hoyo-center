package desktop

import (
	"context"
	"fmt"
	"github.com/egoist/mygo/ui"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const artworkFreshFor = 24 * time.Hour
const maxArtworkBytes = 4 << 20

var artworkDownloads = make(chan struct{}, 4)

func artworkHTTPClient() *http.Client {
	return &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || !officialArtURL(r.URL.String()) {
			return fmt.Errorf("unsupported artwork redirect")
		}
		return nil
	}}
}

// A stale image stays visible if the CDN is unavailable. Only validated images
// are cached; replacement is atomic so interrupted downloads cannot poison it.
func loadArtwork(ctx context.Context, raw, path string, client *http.Client, now time.Time) (*ui.Bitmap, bool) {
	if !officialArtURL(raw) {
		return nil, false
	}
	var cached *ui.Bitmap
	var modified time.Time
	if info, err := os.Stat(path); err == nil && info.Size() <= maxArtworkBytes {
		modified = info.ModTime()
		if b, err := os.ReadFile(path); err == nil {
			cached, _ = ui.DecodeBitmap(b)
		}
		if cached != nil && now.Sub(modified) < artworkFreshFor {
			return cached, true
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return cached, false
	}
	if cached != nil && !modified.IsZero() {
		req.Header.Set("If-Modified-Since", modified.UTC().Format(http.TimeFormat))
	}
	response, err := client.Do(req)
	if err != nil {
		return cached, false
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotModified && cached != nil {
		_ = os.Chtimes(path, now, now)
		return cached, true
	}
	if response.StatusCode != http.StatusOK {
		return cached, false
	}
	b, err := io.ReadAll(io.LimitReader(response.Body, maxArtworkBytes+1))
	if err != nil || len(b) > maxArtworkBytes {
		return cached, false
	}
	img, err := ui.DecodeBitmap(b)
	if err != nil || img == nil {
		return cached, false
	}
	if os.MkdirAll(filepath.Dir(path), 0700) == nil {
		if f, err := os.CreateTemp(filepath.Dir(path), ".artwork-*"); err == nil {
			name := f.Name()
			_, writeErr := f.Write(b)
			closeErr := f.Close()
			if writeErr == nil && closeErr == nil {
				_ = os.Rename(name, path)
			}
			_ = os.Remove(name)
		}
	}
	return img, true
}
