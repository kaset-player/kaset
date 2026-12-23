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

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/update"
	"github.com/kaset-player/kaset/internal/core/version"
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
	checker := &update.Checker{
		Frontend:  s.Frontend(),
		StatePath: statePath,
	}
	return checker.Check(ctx, version.Number, force)
}

// CheckUpdateNotice runs a background update check for this service's frontend and returns a notice banner
// at most once per 12-hour check window across frontends sharing update_state.json.
func (s *Service) CheckUpdateNotice(ctx context.Context) (UpdateNotice, bool) {
	settings, err := loadSettings()
	if err != nil || settings.Update.Mode == "off" {
		return UpdateNotice{}, false
	}
	statePath, err := updateStatePath()
	if err != nil {
		return UpdateNotice{}, false
	}
	checker := &update.Checker{
		Frontend:  s.Frontend(),
		StatePath: statePath,
	}
	res, notify, err := checker.CheckNotice(ctx, version.Number)
	if err != nil || !notify || res.Manifest == nil {
		return UpdateNotice{}, false
	}
	critical := res.Manifest.Severity == "critical"
	text := i18n.T("app.update_banner", res.Manifest.Version)
	if critical {
		text = i18n.T("app.update_banner_critical", res.Manifest.Version)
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
var ErrPeerBlocked = i18n.Err("app.peer_blocked")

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
		label = i18n.T("app.unknown_version")
	}
	return i18n.T("app.peer_block_msg", label, *block)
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
		label = i18n.T("app.unknown_version")
	}
	return i18n.T("app.peer_warn_msg", label)
}

// ApplyUpdate downloads, verifies, and applies the latest signed kaset TUI/CLI release according to install kind.
func (s *Service) ApplyUpdate(ctx context.Context, out io.Writer) error {
	if s.Frontend() != FrontendTUI {
		return i18n.Err("update_frontend.cli_only_kaset")
	}
	return s.applyFrontendUpdate(ctx, FrontendTUI, out)
}

// ApplyFrontendUpdate downloads, verifies, and applies the latest signed release for this service's active frontend.
func (s *Service) ApplyFrontendUpdate(ctx context.Context, out io.Writer) error {
	return s.applyFrontendUpdate(ctx, s.Frontend(), out)
}

func (s *Service) applyFrontendUpdate(ctx context.Context, frontend string, out io.Writer) error {
	res, err := s.CheckUpdate(ctx, true)
	if err != nil {
		return err
	}
	if !res.Available || res.Manifest == nil || res.Artifact == nil {
		_, _ = fmt.Fprint(out, i18n.T("app.update_up_to_date", version.Number))
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	kind := update.DetectFrontendInstallKind(exe, frontend, version.Number)
	switch kind {
	case update.InstallDev:
		_, _ = fmt.Fprint(out, i18n.T("app.update_dev_build", res.Manifest.Version))
		return nil
	case update.InstallArchPacman:
		_, _ = fmt.Fprint(out, i18n.T("app.update_external_managed", res.Manifest.Version, update.InstallHint(kind)))
		return nil
	}
	art := *res.Artifact
	tmpDir, err := os.MkdirTemp("", "kaset-update-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	_, _ = fmt.Fprint(out, i18n.T("app.update_downloading", res.Manifest.Version))
	downloaded, err := update.DownloadAndVerify(ctx, art, update.DefaultPublicKeys(), nil, false, tmpDir)
	if err != nil {
		return err
	}
	backupLibraryDB()

	if runtime.GOOS == "windows" {
		_, _ = fmt.Fprint(out, i18n.T("app.update_windows_ready", downloaded))
		return nil
	}

	candidate := filepath.Join(tmpDir, frontend)
	if err := update.ExtractBinaryForFrontend(downloaded, frontend, candidate); err != nil {
		return err
	}
	if err := update.ApplyBinary(ctx, exe, candidate); err != nil {
		if errors.Is(err, update.ErrPermission) {
			_, _ = fmt.Fprint(out, i18n.T("app.update_permission_hint", exe))
			return nil
		}
		return err
	}
	_, _ = fmt.Fprint(out, i18n.T("app.update_success", res.Manifest.Version, exe))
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
