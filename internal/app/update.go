package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	protocol "github.com/kaset-player/kaset-protocol"

	"github.com/kaset-player/kaset/internal/config"
	"github.com/kaset-player/kaset/internal/update"
	"github.com/kaset-player/kaset/internal/version"
)

// UpdateNotice describes a non-intrusive update banner for the TUI.
type UpdateNotice struct {
	Version  string
	Critical bool
	Text     string
}

func updateStatePath() (string, error) {
	paths, err := config.ResolvePaths()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(paths.Log), "update_state.json"), nil
}

// CleanupOldBinary removes any leftover .old executable after a Windows self-update.
func CleanupOldBinary() {
	if exe, err := os.Executable(); err == nil {
		update.CleanupOldBinary(exe)
	}
}

// CheckUpdate checks the signed release manifest respecting the 12-hour interval when force is false.
func (s *Service) CheckUpdate(ctx context.Context, force bool) (update.CheckResult, error) {
	settings, err := loadSettings()
	if err != nil {
		return update.CheckResult{}, err
	}
	if !force && settings.Update.Mode == "off" {
		return update.CheckResult{CurrentVersion: version.Number}, nil
	}
	statePath, err := updateStatePath()
	if err != nil {
		return update.CheckResult{}, err
	}
	checker := &update.Checker{StatePath: statePath}
	return checker.Check(ctx, version.Number, force)
}

// CheckUpdateNotice runs a background update check and returns a TUI banner if applicable.
func (s *Service) CheckUpdateNotice(ctx context.Context) (UpdateNotice, bool) {
	res, err := s.CheckUpdate(ctx, false)
	if err != nil || !res.Available || res.Skipped || res.Manifest == nil {
		return UpdateNotice{}, false
	}
	critical := res.Manifest.Severity == "critical"
	text := fmt.Sprintf("Yeni sürüm %s var · kaset update", res.Manifest.Version)
	if critical {
		text = fmt.Sprintf("Kritik güncelleme %s var · kaset update", res.Manifest.Version)
	}
	return UpdateNotice{Version: res.Manifest.Version, Critical: critical, Text: text}, true
}

// SkipUpdate suppresses non-critical notifications for the given version.
func (s *Service) SkipUpdate(ver string) error {
	statePath, err := updateStatePath()
	if err != nil {
		return err
	}
	return (&update.Checker{StatePath: statePath}).Skip(ver)
}

// ErrPeerBlocked indicates the remote room server is below a critical compatibility threshold.
var ErrPeerBlocked = errors.New("oda sunucusu kritik güvenlik eşiğinin altında")

var peerBlockGrace = 8 * time.Second

// PeerBlock returns a block reason only when the cached signed manifest has severity=critical
// and a block_below_peer threshold above serverVersion.
func (s *Service) PeerBlock(serverVersion string) string {
	statePath, err := updateStatePath()
	if err != nil {
		return ""
	}
	st, err := update.LoadState(statePath)
	if err != nil || st.Manifest == nil || !time.Now().Before(st.Manifest.ExpiresAt) {
		return ""
	}
	if st.Manifest.Severity != "critical" {
		return ""
	}
	block := st.Manifest.Compat.BlockBelowPeer
	if block == nil || *block == "" {
		return ""
	}
	if !protocol.IsBelowVersion(serverVersion, *block) {
		return ""
	}
	label := serverVersion
	if label == "" {
		label = "bilinmiyor"
	}
	return fmt.Sprintf("Bu sunucu kritik güvenlik eşiğinin altında (%s < %s). Bağlantı 8 sn içinde kapatılacak.", label, *block)
}

// PeerWarning checks a room server's version against the client's cached signed manifest.
func (s *Service) PeerWarning(serverVersion string) string {
	statePath, err := updateStatePath()
	if err != nil {
		return ""
	}
	st, err := update.LoadState(statePath)
	if err != nil || st.Manifest == nil || !time.Now().Before(st.Manifest.ExpiresAt) {
		return ""
	}
	warn := st.Manifest.Compat.WarnBelowPeer
	if warn == nil || *warn == "" {
		return ""
	}
	if !protocol.IsBelowVersion(serverVersion, *warn) {
		return ""
	}
	label := serverVersion
	if label == "" {
		label = "bilinmiyor"
	}
	return fmt.Sprintf("Bu sunucu güncel değil (%s). Sunucu yöneticisine bildir.", label)
}

// ApplyUpdate downloads, verifies, and applies the latest signed release according to install kind.
func (s *Service) ApplyUpdate(ctx context.Context, out io.Writer) error {
	res, err := s.CheckUpdate(ctx, true)
	if err != nil {
		return err
	}
	if !res.Available || res.Manifest == nil {
		_, _ = fmt.Fprintf(out, "Kaset güncel (%s).\n", version.Number)
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	kind := update.DetectInstallKind(exe, version.Number)
	switch kind {
	case update.InstallDev:
		_, _ = fmt.Fprintf(out, "Yeni sürüm %s mevcut, ancak yerel geliştirme (dev) derlemesi kullanıyorsun.\n", res.Manifest.Version)
		return nil
	case update.InstallArchPacman:
		_, _ = fmt.Fprintf(out, "Yeni sürüm %s mevcut. %s\n", res.Manifest.Version, update.InstallHint(kind))
		return nil
	}
	platformKey := update.CurrentPlatformKey()
	art, ok := res.Manifest.Artifacts[platformKey]
	if !ok {
		return fmt.Errorf("%s platformu için yayın paketi bulunamadı", platformKey)
	}
	tmpDir, err := os.MkdirTemp("", "kaset-update-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	_, _ = fmt.Fprintf(out, "Kaset %s indiriliyor ve doğrulanıyor…\n", res.Manifest.Version)
	downloaded, err := update.DownloadAndVerify(ctx, art, update.DefaultPublicKeys(), nil, false, tmpDir)
	if err != nil {
		return err
	}
	backupLibraryDB()

	if runtime.GOOS == "windows" {
		_, _ = fmt.Fprintf(out, "Doğrulanan Windows kurucusu hazır: %s\nKurulumu tamamlamak için kurucuyu çalıştır.\n", downloaded)
		return nil
	}

	candidate := filepath.Join(tmpDir, "kaset")
	if err := update.ExtractBinaryFromTarGz(downloaded, candidate); err != nil {
		return err
	}
	if err := update.ApplyBinary(ctx, exe, candidate); err != nil {
		if errors.Is(err, update.ErrPermission) {
			_, _ = fmt.Fprintf(out, "Paket doğrulandı ancak %s konumuna yazma izni yok.\nGüncellemek için çalıştır: sudo kaset update\n", exe)
			return nil
		}
		return err
	}
	_, _ = fmt.Fprintf(out, "Kaset %s sürümüne güncellendi (önceki kopya: %s.prev).\n", res.Manifest.Version, exe)
	return nil
}

func backupLibraryDB() {
	paths, err := config.ResolvePaths()
	if err != nil {
		return
	}
	data, err := os.ReadFile(paths.Library)
	if err != nil {
		return
	}
	_ = os.WriteFile(paths.Library+".bak", data, 0o600)
}
