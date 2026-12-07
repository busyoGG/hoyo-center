package desktop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"github.com/egoist/mygo/ui"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type artworkRoundTrip func(*http.Request) (*http.Response, error)

func (f artworkRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func artworkPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			im.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func TestArtworkDownloadCacheRefreshAndFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "artwork", "test.img")
	now := time.Now()
	first := artworkPNG(t, color.RGBA{R: 255, A: 255})
	second := artworkPNG(t, color.RGBA{G: 255, A: 255})
	calls := 0
	status := 200
	payload := first
	client := &http.Client{Transport: artworkRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(payload)), Header: make(http.Header)}, nil
	})}
	raw := "https://act-webstatic.mihoyo.com/test.png"
	if im, ok := loadArtwork(context.Background(), raw, path, client, now); im == nil || !ok || calls != 1 {
		t.Fatal("download", im, ok, calls)
	}
	if im, ok := loadArtwork(context.Background(), raw, path, client, now); im == nil || !ok || calls != 1 {
		t.Fatal("fresh cache downloaded again")
	}
	old := now.Add(-48 * time.Hour)
	os.Chtimes(path, old, old)
	payload = second
	if im, ok := loadArtwork(context.Background(), raw, path, client, now); im == nil || !ok || calls != 2 {
		t.Fatal("stale cache not refreshed")
	}
	b, _ := os.ReadFile(path)
	if !bytes.Equal(b, second) {
		t.Fatal("image not updated")
	}
	os.Chtimes(path, old, old)
	status = 304
	if im, ok := loadArtwork(context.Background(), raw, path, client, now); im == nil || !ok {
		t.Fatal("304 lost cache")
	}
	os.Chtimes(path, old, old)
	status = 503
	if im, ok := loadArtwork(context.Background(), raw, path, client, now); im == nil || ok {
		t.Fatal("offline lost stale image")
	}
	status = 200
	payload = []byte("not an image")
	if im, ok := loadArtwork(context.Background(), raw, path, client, now); im == nil || ok {
		t.Fatal("bad response replaced stale image")
	}
	b, _ = os.ReadFile(path)
	if !bytes.Equal(b, second) {
		t.Fatal("failed load changed disk cache")
	}
	missing := filepath.Join(t.TempDir(), "missing.img")
	if im, ok := loadArtwork(context.Background(), raw, missing, client, now); im != nil || ok {
		t.Fatal("invalid payload accepted")
	}
	n := calls
	if im, _ := loadArtwork(context.Background(), "https://example.com/test.png", missing, client, now); im != nil || calls != n {
		t.Fatal("untrusted host requested")
	}
}

// Opt-in previews read only caller-selected cached artwork. No game images are
// compiled into this test or application, and test runs never need the network.
func previewArtwork(t *testing.T) map[string]string {
	t.Helper()
	file := os.Getenv("HOYO_ARTWORK_PREVIEW_INDEX")
	if file == "" {
		return nil
	}
	raw, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	urls := map[string]string{}
	if e = json.Unmarshal(raw, &urls); e != nil {
		t.Fatal(e)
	}
	for name, u := range urls {
		if !officialArtURL(u) {
			t.Fatal("invalid preview artwork", name)
		}
		sum := sha256.Sum256([]byte(u))
		raw, e = os.ReadFile(filepath.Join(apppaths.Root(), "artwork", fmt.Sprintf("%x.img", sum)))
		if e != nil {
			t.Fatal(name, e)
		}
		im, e := ui.DecodeBitmap(raw)
		if e != nil {
			t.Fatal(name, e)
		}
		gachaArt.Lock()
		gachaArt.images[u] = im
		gachaArt.Unlock()
	}
	return urls
}
