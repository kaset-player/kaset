// Package thumb downloads and renders video thumbnails.
package thumb

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

const maxJPEG = 2 << 20

// Load reads a cached thumbnail or downloads and atomically caches it.
func Load(ctx context.Context, client *http.Client, dir, id string) (image.Image, error) {
	path := filepath.Join(dir, id+".jpg")
	if data, err := os.ReadFile(path); err == nil {
		if img, err := decodeJPEG(data); err == nil {
			return img, nil
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://i.ytimg.com/vi/"+id+"/hqdefault.jpg", nil)
	if err != nil {
		return nil, fmt.Errorf("küçük resim isteği: %w", err)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("küçük resim indirilemedi: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("küçük resim indirilemedi: HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxJPEG+1))
	if err != nil {
		return nil, fmt.Errorf("küçük resim okunamadı: %w", err)
	}
	img, err := decodeJPEG(data)
	if err != nil {
		return nil, fmt.Errorf("küçük resim geçersiz: %w", err)
	}
	if err := save(dir, path, data); err != nil {
		return nil, fmt.Errorf("küçük resim önbelleğe yazılamadı: %w", err)
	}
	return img, nil
}

func decodeJPEG(data []byte) (image.Image, error) {
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if len(data) > maxJPEG || config.Width > 4096 || config.Height > 4096 {
		return nil, fmt.Errorf("JPEG boyut sınırını aşıyor")
	}
	return jpeg.Decode(bytes.NewReader(data))
}

func save(dir, path string, data []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".thumb-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}
