package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/platform"
)

// RoomServer holds local connection preferences for a lobby.
type RoomServer struct {
	URL      string `json:"url"`
	Name     string `json:"name"`
	Username string `json:"username,omitempty"`
}

func roomServersPath() (string, error) {
	paths, err := ResolvePaths()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(paths.Config), "servers.json"), nil
}

// RoomServers returns locally saved lobby profiles.
func RoomServers() ([]RoomServer, error) {
	path, err := roomServersPath()
	if err != nil {
		return nil, err
	}
	return readRoomServers(path)
}

func readRoomServers(path string) ([]RoomServer, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, i18n.Errorf("config.servers_read", err)
	}
	defer func() { _ = file.Close() }()
	decoder := json.NewDecoder(io.LimitReader(file, 256<<10))
	var servers []RoomServer
	if err := decoder.Decode(&servers); err != nil {
		return nil, i18n.Errorf("config.servers_read", err)
	}
	if decoder.Decode(new(any)) != io.EOF || len(servers) > 100 {
		return nil, i18n.Err("config.servers_invalid")
	}
	return servers, nil
}

// SaveRoomServer adds a profile or updates its nonempty fields.
func SaveRoomServer(ctx context.Context, update RoomServer) error {
	path, err := roomServersPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return i18n.Errorf("config.servers_dir", err)
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return i18n.Errorf("config.servers_lock", err)
	}
	defer func() { _ = lock.Close() }()
	if err := waitFileLock(ctx, lock, i18n.T("config.servers_lock_name")); err != nil {
		return err
	}
	servers, err := readRoomServers(path)
	if err != nil {
		return err
	}
	for i := range servers {
		if servers[i].URL != update.URL {
			continue
		}
		if update.Name != "" {
			servers[i].Name = update.Name
		}
		if update.Username != "" {
			servers[i].Username = update.Username
		}
		return writeRoomServers(path, servers)
	}
	if len(servers) >= 100 {
		return i18n.Err("config.servers_limit")
	}
	return writeRoomServers(path, append(servers, update))
}

// SetDefaultRoomServer moves or inserts profile at index 0 of servers.json so it becomes the default server.
func SetDefaultRoomServer(ctx context.Context, profile RoomServer) error {
	path, err := roomServersPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return i18n.Errorf("config.servers_dir", err)
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return i18n.Errorf("config.servers_lock", err)
	}
	defer func() { _ = lock.Close() }()
	if err := waitFileLock(ctx, lock, i18n.T("config.servers_lock_name")); err != nil {
		return err
	}
	servers, err := readRoomServers(path)
	if err != nil {
		return err
	}
	merged := profile
	rest := make([]RoomServer, 0, len(servers))
	for _, existing := range servers {
		if existing.URL == profile.URL {
			if merged.Name == "" {
				merged.Name = existing.Name
			}
			if merged.Username == "" {
				merged.Username = existing.Username
			}
			continue
		}
		rest = append(rest, existing)
	}
	if len(rest)+1 > 100 {
		return i18n.Err("config.servers_limit")
	}
	return writeRoomServers(path, append([]RoomServer{merged}, rest...))
}

func waitFileLock(ctx context.Context, lock *os.File, label string) error {
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		locked, err := platform.TryLockFile(lock)
		if locked {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s: %w", label, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func writeRoomServers(path string, servers []RoomServer) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".servers-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(servers)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return i18n.Errorf("config.servers_write", err)
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return i18n.Errorf("config.servers_save", err)
	}
	return nil
}
