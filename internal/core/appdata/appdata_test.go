package appdata

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

func TestEnsureNewerOlderAndEqualSchemaVersions(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })

	t.Run("newer version refuses without modifying files", func(t *testing.T) {
		dir := t.TempDir()
		future := Meta{
			SchemaVersion: 5,
			WrittenBy:     WrittenBy{App: "kaset-gui", Version: "0.9.0"},
			UpdatedAt:     time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC),
		}
		if err := Write(dir, future); err != nil {
			t.Fatal(err)
		}
		beforeBytes, err := os.ReadFile(MetaPath(dir))
		if err != nil {
			t.Fatal(err)
		}

		migrated := false
		_, err = Ensure(context.Background(), dir, 2, WrittenBy{App: "kaset", Version: "0.3.1"}, func(context.Context) error {
			migrated = true
			return nil
		})
		var newer *NewerSchemaError
		if !errors.As(err, &newer) {
			t.Fatalf("expected *NewerSchemaError, got %T (%v)", err, err)
		}
		if migrated {
			t.Fatal("migrate callback must not run when data schema is newer")
		}
		if newer.DataVersion != 5 || newer.SupportedVersion != 2 || newer.WrittenBy.App != "kaset-gui" {
			t.Fatalf("unexpected NewerSchemaError fields: %+v", newer)
		}
		if !strings.Contains(newer.Error(), "update") || !strings.Contains(newer.Error(), "kaset-gui 0.9.0") {
			t.Fatalf("expected clear update prompt in error message, got %q", newer.Error())
		}
		afterBytes, err := os.ReadFile(MetaPath(dir))
		if err != nil || !bytes.Equal(beforeBytes, afterBytes) {
			t.Fatal("meta.json was modified on newer schema refusal")
		}
	})

	t.Run("older version runs migration and updates meta.json", func(t *testing.T) {
		dir := t.TempDir()
		if err := Write(dir, Meta{
			SchemaVersion: 1,
			WrittenBy:     WrittenBy{App: "kaset", Version: "0.2.0"},
		}); err != nil {
			t.Fatal(err)
		}
		migrated := false
		outcome, err := Ensure(context.Background(), dir, 2, WrittenBy{App: "kaset-gui", Version: "0.4.0"}, func(context.Context) error {
			migrated = true
			return nil
		})
		if err != nil || outcome != OutcomeMigrated || !migrated {
			t.Fatalf("expected OutcomeMigrated, got outcome=%v migrated=%t err=%v", outcome, migrated, err)
		}
		got, err := Read(dir)
		if err != nil || got.SchemaVersion != 2 || got.WrittenBy.App != "kaset-gui" || got.WrittenBy.Version != "0.4.0" {
			t.Fatalf("unexpected updated Meta: %+v err=%v", got, err)
		}
	})

	t.Run("equal version continues without running migration or rewriting meta.json", func(t *testing.T) {
		dir := t.TempDir()
		initial := Meta{
			SchemaVersion: 2,
			WrittenBy:     WrittenBy{App: "kaset", Version: "0.3.1"},
			UpdatedAt:     time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC),
		}
		if err := Write(dir, initial); err != nil {
			t.Fatal(err)
		}
		beforeBytes, err := os.ReadFile(MetaPath(dir))
		if err != nil {
			t.Fatal(err)
		}
		migrated := false
		outcome, err := Ensure(context.Background(), dir, 2, WrittenBy{App: "kaset-gui", Version: "0.3.1"}, func(context.Context) error {
			migrated = true
			return nil
		})
		if err != nil || outcome != OutcomeEqual || migrated {
			t.Fatalf("expected OutcomeEqual with no migration, got outcome=%v migrated=%t err=%v", outcome, migrated, err)
		}
		afterBytes, err := os.ReadFile(MetaPath(dir))
		if err != nil || !bytes.Equal(beforeBytes, afterBytes) {
			t.Fatal("equal schema version unexpectedly rewrote meta.json")
		}
	})
}
