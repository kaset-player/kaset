package thumb

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"os"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetchCachesRawJPEGBytesAndPath(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.Set(0, 0, color.RGBA{R: 200, G: 100, B: 50, A: 255})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	calls := 0
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       nopCloser{bytes.NewReader(raw)},
			}, nil
		}),
	}
	dir := t.TempDir()
	asset, err := Fetch(context.Background(), client, dir, "dQw4w9WgXcQ")
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	if calls != 1 || asset.Path == "" || !bytes.Equal(asset.Data, raw) {
		t.Fatalf("unexpected asset: calls=%d path=%q len=%d", calls, asset.Path, len(asset.Data))
	}
	onDisk, err := os.ReadFile(asset.Path)
	if err != nil || !bytes.Equal(onDisk, raw) {
		t.Fatalf("cached file mismatch: err=%v", err)
	}
	// Second Fetch hits disk cache with no HTTP call.
	asset2, err := Fetch(context.Background(), client, dir, "dQw4w9WgXcQ")
	if err != nil || calls != 1 || asset2.Path != asset.Path {
		t.Fatalf("expected disk cache hit: calls=%d err=%v", calls, err)
	}
}

type nopCloser struct{ *bytes.Reader }

func (nopCloser) Close() error { return nil }
