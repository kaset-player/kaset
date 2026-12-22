// Package thumb downloads and caches video thumbnail JPEGs on disk.
package thumb

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

const maxJPEG = 2 << 20

// Asset holds a cached thumbnail file path and its validated JPEG bytes.
type Asset struct {
	Path string
	Data []byte
}

// Fetch reads a cached thumbnail or downloads, validates, and atomically caches its JPEG bytes.
func Fetch(ctx context.Context, client *http.Client, dir, id string) (Asset, error) {
	path := filepath.Join(dir, id+".jpg")
	if data, err := os.ReadFile(path); err == nil {
		if _, err := decodeJPEG(data); err == nil {
			return Asset{Path: path, Data: data}, nil
		}
	}
	data, _, err := fetchAndSave(ctx, client, dir, path, id)
	if err != nil {
		return Asset{}, err
	}
	return Asset{Path: path, Data: data}, nil
}

// Load reads a cached thumbnail or downloads and atomically caches it as an image.Image.
func Load(ctx context.Context, client *http.Client, dir, id string) (image.Image, error) {
	path := filepath.Join(dir, id+".jpg")
	if data, err := os.ReadFile(path); err == nil {
		if img, err := decodeJPEG(data); err == nil {
			return img, nil
		}
	}
	_, img, err := fetchAndSave(ctx, client, dir, path, id)
	return img, err
}

func fetchAndSave(ctx context.Context, client *http.Client, dir, path, id string) ([]byte, image.Image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://i.ytimg.com/vi/"+id+"/hqdefault.jpg", nil)
	if err != nil {
		return nil, nil, i18n.Errorf("thumb.request", err)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, nil, i18n.Errorf("thumb.download", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, nil, i18n.Errorf("thumb.http_status", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxJPEG+1))
	if err != nil {
		return nil, nil, i18n.Errorf("thumb.read", err)
	}
	img, err := decodeJPEG(data)
	if err != nil {
		return nil, nil, i18n.Errorf("thumb.invalid", err)
	}
	if err := save(dir, path, data); err != nil {
		return nil, nil, i18n.Errorf("thumb.cache_write", err)
	}
	return data, img, nil
}

func decodeJPEG(data []byte) (image.Image, error) {
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if len(data) > maxJPEG || config.Width > 4096 || config.Height > 4096 {
		return nil, i18n.Err("thumb.jpeg_limit")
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
