package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoomServerProfilePersistsAcrossReads(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	ctx := t.Context()
	url := "https://example.org"
	if err := SaveRoomServer(ctx, RoomServer{URL: url, Name: "Arkadaşlar"}); err != nil {
		t.Fatal(err)
	}
	if err := SaveRoomServer(ctx, RoomServer{URL: url, Username: "Ada"}); err != nil {
		t.Fatal(err)
	}
	list, err := RoomServers()
	if err != nil || len(list) != 1 || list[0] != (RoomServer{URL: url, Name: "Arkadaşlar", Username: "Ada"}) {
		t.Fatalf("persisted profile: %+v, %v", list, err)
	}
	info, err := os.Stat(filepath.Join(dir, "kaset", "servers.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("profile permissions: %v, %v", info, err)
	}
}
