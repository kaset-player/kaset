package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveUISettingCreatesUpdatesAndPreservesComments(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "kaset", "config.toml")

	// Creating from scratch works.
	if err := SaveUISetting(cfgPath, "language", "tr"); err != nil {
		t.Fatalf("SaveUISetting create: %v", err)
	}
	s, err := Load(cfgPath)
	if err != nil || s.UI.Language != "tr" || s.UI.Theme != "default" {
		t.Fatalf("Load after create: %+v err=%v", s, err)
	}

	// Existing comments and other sections are preserved when adding theme and updating language.
	initial := "# Personal config\nsearch_limit = 15\n\n[player]\nvolume = 55\n"
	if err := os.WriteFile(cfgPath, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveUISetting(cfgPath, "theme", "dark"); err != nil {
		t.Fatalf("SaveUISetting theme: %v", err)
	}
	if err := SaveUISetting(cfgPath, "language", "en"); err != nil {
		t.Fatalf("SaveUISetting language: %v", err)
	}
	if err := SaveUISetting(cfgPath, "theme", "high-contrast"); err != nil {
		t.Fatalf("SaveUISetting theme update: %v", err)
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "# Personal config") || !strings.Contains(text, "volume = 55") {
		t.Fatalf("existing comments/settings were lost:\n%s", text)
	}
	s, err = Load(cfgPath)
	if err != nil {
		t.Fatalf("Load after updates: %v", err)
	}
	if s.SearchLimit != 15 || s.Player.Volume != 55 || s.UI.Theme != "high-contrast" || s.UI.Language != "en" {
		t.Fatalf("unexpected reloaded settings: %+v", s)
	}

	musicDir := filepath.Join(t.TempDir(), "custom-music")
	if err := SaveMusicDir(cfgPath, musicDir); err != nil {
		t.Fatalf("SaveMusicDir: %v", err)
	}
	if err := SaveBrowserCookies(cfgPath, "firefox:Default"); err != nil {
		t.Fatalf("SaveBrowserCookies: %v", err)
	}
	s, err = Load(cfgPath)
	if err != nil {
		t.Fatalf("Load after music_dir/cookies update: %v", err)
	}
	if s.MusicDir != musicDir || s.YouTube.CookiesFromBrowser != "firefox:Default" || s.SearchLimit != 15 {
		t.Fatalf("unexpected settings after music_dir/cookies update: %+v", s)
	}
	if err := SaveBrowserCookies(cfgPath, "invalid-browser-xyz"); err == nil {
		t.Fatal("expected SaveBrowserCookies to reject unsupported browser")
	}

	if err := SaveUpdateMode(cfgPath, "off"); err != nil {
		t.Fatalf("SaveUpdateMode: %v", err)
	}
	if err := SaveAudioFormat(cfgPath, "mp3"); err != nil {
		t.Fatalf("SaveAudioFormat: %v", err)
	}
	if err := SaveEqualizer(cfgPath, "bass"); err != nil {
		t.Fatalf("SaveEqualizer: %v", err)
	}
	if err := SaveRoomChatOverlay(cfgPath, false); err != nil {
		t.Fatalf("SaveRoomChatOverlay: %v", err)
	}
	if err := SaveShareLocalHash(cfgPath, false); err != nil {
		t.Fatalf("SaveShareLocalHash: %v", err)
	}
	if err := SaveMaxParallelDownloads(cfgPath, 4); err != nil {
		t.Fatalf("SaveMaxParallelDownloads: %v", err)
	}
	s, err = Load(cfgPath)
	if err != nil {
		t.Fatalf("Load after extended settings: %v", err)
	}
	if s.Update.Mode != "off" || s.AudioFormat != "mp3" || s.Player.Equalizer != "bass" ||
		s.Player.RoomChatOverlay || s.LocalMedia.ShareHash || s.MaxParallelDownloads != 4 {
		t.Fatalf("unexpected extended settings: %+v", s)
	}
}
