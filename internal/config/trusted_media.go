package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
		return fmt.Errorf("onaylanacak bağlantı boş olamaz")
	}
	path, err := trustedMediaPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("güvenilen medya dizini: %w", err)
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("güvenilen medya kilidi: %w", err)
	}
	defer func() { _ = lock.Close() }()
	if err := waitFileLock(ctx, lock, "güvenilen medya kilidi"); err != nil {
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

func readTrustedMedia(path string) ([]string, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("güvenilen medya listesi okunamadı: %w", err)
	}
	defer func() { _ = file.Close() }()
	decoder := json.NewDecoder(io.LimitReader(file, 1024<<10))
	var list []string
	if err := decoder.Decode(&list); err != nil {
		return nil, fmt.Errorf("güvenilen medya listesi okunamadı: %w", err)
	}
	if decoder.Decode(new(any)) != io.EOF || len(list) > maxTrustedExternalMedia {
		return nil, fmt.Errorf("güvenilen medya listesi geçersiz")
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
		return fmt.Errorf("güvenilen medya listesi yazılamadı: %w", err)
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return fmt.Errorf("güvenilen medya listesi kaydedilemedi: %w", err)
	}
	return nil
}
