package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
)

func TestRoomClientIDIsStableAndScoped(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	identity, err := LoadRoomIdentity()
	if err != nil {
		t.Fatal(err)
	}
	first := identity.ForOrigin("https://example.org")
	same, err := LoadRoomIdentity()
	if err != nil || first != same.ForOrigin("https://EXAMPLE.ORG") {
		t.Fatalf("identifier changed: %v", err)
	}
	if other := identity.ForOrigin("https://example.net"); other == first {
		t.Fatalf("identifier was reused: %q", other)
	}
	if err := identity.Verify(); err != nil {
		t.Fatal(err)
	}
	id, err := uuid.Parse(first)
	if err != nil || id.Version() != 8 {
		t.Fatalf("invalid scoped UUID: %v, %v", id, err)
	}
	path := filepath.Join(dir, "kaset", "client-id")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("identity permissions: %v, %v", info, err)
	}
	replacement, err := uuid.NewRandom()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(replacement.String()+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := identity.Verify(); err == nil {
		t.Fatal("changed identity was accepted")
	}
	if identity.ForOrigin("https://example.org") != first {
		t.Fatal("the pinned seed changed")
	}
}
