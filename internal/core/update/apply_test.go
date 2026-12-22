//go:build !windows

package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestApplyBinaryAtomicReplaceRollbackAndPermissions(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "kaset")
	goodNew := filepath.Join(dir, "kaset.new")
	badNew := filepath.Join(dir, "kaset.bad")

	oldScript := "#!/bin/sh\necho 'kaset version 0.2.1'\n"
	newScript := "#!/bin/sh\necho 'kaset version 0.2.2'\n"
	badScript := "#!/bin/sh\nexit 1\n"

	if err := os.WriteFile(target, []byte(oldScript), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goodNew, []byte(newScript), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badNew, []byte(badScript), 0o755); err != nil {
		t.Fatal(err)
	}

	// Failing candidate binary is rejected before replacing target.
	if err := ApplyBinary(context.Background(), target, badNew); err == nil {
		t.Fatal("expected failing candidate binary to be rejected")
	}
	got, _ := os.ReadFile(target)
	if string(got) != oldScript {
		t.Fatal("target binary was modified after failing candidate check")
	}

	// Valid candidate replaces target atomically and leaves .prev backup.
	if err := ApplyBinary(context.Background(), target, goodNew); err != nil {
		t.Fatalf("ApplyBinary failed: %v", err)
	}
	got, _ = os.ReadFile(target)
	if string(got) != newScript {
		t.Fatalf("target binary not updated: %q", string(got))
	}
	prev, err := os.ReadFile(target + ".prev")
	if err != nil || string(prev) != oldScript {
		t.Fatalf("expected .prev backup with old binary, got err=%v data=%q", err, string(prev))
	}

	// Read-only directory returns ErrPermission cleanly (never invokes sudo).
	roDir := filepath.Join(dir, "readonly")
	if err := os.MkdirAll(roDir, 0o755); err != nil {
		t.Fatal(err)
	}
	roTarget := filepath.Join(roDir, "kaset")
	if err := os.WriteFile(roTarget, []byte(oldScript), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(roDir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(roDir, 0o755) }()

	if err := ApplyBinary(context.Background(), roTarget, goodNew); !errors.Is(err, ErrPermission) {
		t.Fatalf("expected ErrPermission for read-only dir, got: %v", err)
	}
}
