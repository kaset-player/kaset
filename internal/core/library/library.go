// Package library persists tracks, playlists and download state in SQLite.
package library

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// ErrNotFound indicates an absent track or playlist.
var ErrNotFound = i18n.Err("library.not_found")

//go:embed migrations/*.sql
var migrations embed.FS

// Store is an open library database.
type Store struct{ db *sql.DB }

// Open opens a database and runs pending migrations.
func Open(ctx context.Context, path string) (*Store, error) {
	var uri url.URL
	if path == ":memory:" {
		uri = url.URL{Scheme: "file", Opaque: ":memory:"}
	} else {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, i18n.Errorf("library.dir_failed", err)
		}
		uri = databaseFileURI(filepath.ToSlash(path))
	}
	uri.RawQuery = "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, i18n.Errorf("library.open_failed", err)
	}
	db.SetMaxOpenConns(1)
	if err := migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, i18n.Errorf("library.migration_failed", err)
	}
	return &Store{db}, nil
}

func databaseFileURI(path string) url.URL {
	// SQLite expects a drive letter after the leading slash in a file URI.
	if len(path) >= 3 && path[1] == ':' && strings.HasPrefix(path[2:], "/") {
		path = "/" + path
	}
	return url.URL{Scheme: "file", Path: path}
}

// Close releases the database connection.
func (s *Store) Close() error { return s.db.Close() }

func migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	for i, file := range files {
		if i < version {
			continue
		}
		content, err := migrations.ReadFile("migrations/" + file.Name())
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(content)); err != nil {
			return fmt.Errorf("%s: %w", file.Name(), err)
		}
		if _, err := tx.ExecContext(ctx, "PRAGMA user_version = "+strconv.Itoa(i+1)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
