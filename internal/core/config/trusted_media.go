package config

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

const maxTrustedExternalMedia = 2000

func trustedMediaPath() (string, error) {
	paths, err := ResolvePaths()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(paths.Config), "trusted_media.json"), nil
}

// TrustedExternalMedia returns locally remembered external media URLs.
func TrustedExternalMedia() ([]string, error) {
	path, err := trustedMediaPath()
	if err != nil {
		return nil, err
	}
	return readTrustedMedia(path)
}

// IsTrustedExternalMedia reports whether the user has previously trusted rawURL.
func IsTrustedExternalMedia(rawURL string) (bool, error) {
	list, err := TrustedExternalMedia()
	if err != nil {
		return false, err
	}
	return slices.Contains(list, rawURL), nil
}

// TrustExternalMedia persists rawURL as locally approved for future rooms and sessions.
func TrustExternalMedia(ctx context.Context, rawURL string) error {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return i18n.Err("config.trusted_url_empty")
	}
	path, err := trustedMediaPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return i18n.Errorf("config.trusted_dir", err)
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return i18n.Errorf("config.trusted_lock", err)
	}
	defer func() { _ = lock.Close() }()
	if err := waitFileLock(ctx, lock, i18n.T("config.trusted_lock_name")); err != nil {
		return err
	}
	list, err := readTrustedMedia(path)
	if err != nil {
		return err
	}
	if idx := slices.Index(list, rawURL); idx >= 0 {
		list = slices.Delete(list, idx, idx+1)
	}
	list = append(list, rawURL)
	if len(list) > maxTrustedExternalMedia {
		list = list[len(list)-maxTrustedExternalMedia:]
	}
	return writeTrustedMedia(path, list)
}

// UntrustExternalMedia removes rawURL from the locally approved external media list.
func UntrustExternalMedia(ctx context.Context, rawURL string) error {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil
	}
	return mutateTrustedMedia(ctx, func(list []string) []string {
		if idx := slices.Index(list, rawURL); idx >= 0 {
			list = slices.Delete(list, idx, idx+1)
		}
		return list
	})
}

// ReplaceTrustedExternalMedia updates oldURL to newURL in place while deduplicating entries.
func ReplaceTrustedExternalMedia(ctx context.Context, oldURL, newURL string) error {
	oldURL = strings.TrimSpace(oldURL)
	newURL = strings.TrimSpace(newURL)
	if newURL == "" {
		return i18n.Err("config.trusted_url_empty")
	}
	return mutateTrustedMedia(ctx, func(list []string) []string {
		idx := slices.Index(list, oldURL)
		if idx >= 0 {
			list[idx] = newURL
		} else {
			list = append(list, newURL)
		}
		// Deduplicate while preserving order.
		seen := make(map[string]bool, len(list))
		out := make([]string, 0, len(list))
		for _, item := range list {
			if !seen[item] {
				seen[item] = true
				out = append(out, item)
			}
		}
		if len(out) > maxTrustedExternalMedia {
			out = out[len(out)-maxTrustedExternalMedia:]
		}
		return out
	})
}

// ClearTrustedExternalMedia removes all saved external media approvals.
func ClearTrustedExternalMedia(ctx context.Context) error {
	return mutateTrustedMedia(ctx, func(_ []string) []string {
		return []string{}
	})
}

func mutateTrustedMedia(ctx context.Context, fn func([]string) []string) error {
	path, err := trustedMediaPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return i18n.Errorf("config.trusted_dir", err)
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return i18n.Errorf("config.trusted_lock", err)
	}
	defer func() { _ = lock.Close() }()
	if err := waitFileLock(ctx, lock, i18n.T("config.trusted_lock_name")); err != nil {
		return err
	}
	list, err := readTrustedMedia(path)
	if err != nil {
		return err
	}
	return writeTrustedMedia(path, fn(list))
}

func readTrustedMedia(path string) ([]string, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, i18n.Errorf("config.trusted_read", err)
	}
	defer func() { _ = file.Close() }()
	decoder := json.NewDecoder(io.LimitReader(file, 1024<<10))
	var list []string
	if err := decoder.Decode(&list); err != nil {
		return nil, i18n.Errorf("config.trusted_read", err)
	}
	if decoder.Decode(new(any)) != io.EOF || len(list) > maxTrustedExternalMedia {
		return nil, i18n.Err("config.trusted_invalid")
	}
	return list, nil
}

func writeTrustedMedia(path string, list []string) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".trusted-media-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(list)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return i18n.Errorf("config.trusted_write", err)
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return i18n.Errorf("config.trusted_save", err)
	}
	return nil
}
