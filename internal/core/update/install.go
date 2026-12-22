package update

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// InstallKind identifies how the running Kaset binary was installed.
type InstallKind string

const (
	InstallDev            InstallKind = "dev"
	InstallArchPacman     InstallKind = "arch-pacman"
	InstallPortableSystem InstallKind = "portable-system"
	InstallPortableUser   InstallKind = "portable-user"
	InstallWindowsUser    InstallKind = "windows-user"
)

// ErrPermission indicates elevated privileges are required to replace the binary.
var ErrPermission = i18n.Err("update.permission_denied")

// DetectInstallKind classifies the running executable's installation mode for the default kaset binary.
func DetectInstallKind(exePath, ver string) InstallKind {
	return DetectFrontendInstallKind(exePath, "kaset", ver)
}

// DetectFrontendInstallKind classifies the running executable's installation mode for frontend.
func DetectFrontendInstallKind(exePath, frontend, ver string) InstallKind {
	if strings.EqualFold(strings.TrimSpace(ver), "dev") || ver == "" {
		return InstallDev
	}
	if frontend == "" {
		frontend = "kaset"
	}
	clean := filepath.Clean(exePath)
	if runtime.GOOS == "windows" {
		return InstallWindowsUser
	}
	if clean == "/usr/bin/"+frontend {
		return InstallArchPacman
	}
	if strings.HasPrefix(clean, "/usr/local/") || strings.HasPrefix(clean, "/opt/") {
		return InstallPortableSystem
	}
	return InstallPortableUser
}

// InstallHint returns a localized update instruction tailored to kind.
func InstallHint(kind InstallKind) string {
	switch kind {
	case InstallPortableSystem:
		return "sudo kaset update"
	case InstallPortableUser:
		return "kaset update"
	case InstallWindowsUser:
		return i18n.T("update.hint_windows")
	case InstallArchPacman:
		return i18n.T("update.hint_arch")
	default:
		return i18n.T("update.hint_dev")
	}
}

// CurrentPlatformKey returns the manifest artifact key for this OS/architecture.
func CurrentPlatformKey() string {
	return runtime.GOOS + "-" + runtime.GOARCH
}

// CandidateArtifactKeys returns the ordered manifest artifact keys for frontend on goos/goarch.
// For "kaset", it checks "kaset-<os>-<arch>" first and falls back to "<os>-<arch>".
// For any other frontend (such as "kaset-gui"), it checks only "<frontend>-<os>-<arch>".
func CandidateArtifactKeys(frontend, goos, goarch string) []string {
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	platform := goos + "-" + goarch
	frontend = strings.TrimSpace(frontend)
	if frontend == "" || frontend == "kaset" {
		return []string{"kaset-" + platform, platform}
	}
	return []string{frontend + "-" + platform}
}

// ResolveArtifactFor looks up the release artifact matching frontend on goos/goarch.
func ResolveArtifactFor(m Manifest, frontend, goos, goarch string) (Artifact, string, bool) {
	for _, key := range CandidateArtifactKeys(frontend, goos, goarch) {
		if art, ok := m.Artifacts[key]; ok {
			return art, key, true
		}
	}
	return Artifact{}, "", false
}

// DownloadAndVerify downloads an artifact and its .sig file, verifying exact size, SHA-256, and Ed25519 signature.
func DownloadAndVerify(ctx context.Context, art Artifact, keys []ed25519.PublicKey, client *http.Client, allowLocal bool, destDir string) (string, error) {
	if !AllowedDownloadURL(art.URL, allowLocal) {
		return "", ErrDisallowedURL
	}
	if art.Size <= 0 || art.Size > 128<<20 || len(art.SHA256) != 64 {
		return "", i18n.Err("update.pkg_invalid")
	}
	if client == nil {
		client = (&Checker{AllowLocalHTTP: allowLocal}).httpClient(true)
		client.Timeout = 2 * time.Minute
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, art.URL, nil)
	if err != nil {
		return "", err
	}
	res, err := client.Do(req)
	if err != nil {
		return "", i18n.Errorf("update.pkg_download", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", i18n.Errorf("update.pkg_http", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, art.Size+1))
	if err != nil {
		return "", i18n.Errorf("update.pkg_read", err)
	}
	if int64(len(data)) != art.Size {
		return "", i18n.Errorf("update.pkg_size_mismatch", len(data), art.Size)
	}
	sum := sha256.Sum256(data)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), art.SHA256) {
		return "", i18n.Err("update.pkg_sha_mismatch")
	}
	sigData, err := fetchBytes(ctx, client, art.URL+".sig", 4096)
	if err != nil {
		return "", i18n.Errorf("update.pkg_sig", err)
	}
	if !VerifySignature(data, sigData, keys) {
		return "", ErrInvalidSignature
	}
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return "", err
	}
	outPath := filepath.Join(destDir, filepath.Base(art.URL))
	if err := os.WriteFile(outPath, data, 0o600); err != nil {
		return "", err
	}
	return outPath, nil
}

// ExtractBinaryFromTarGz extracts bin/kaset from a verified Linux release archive into destPath.
func ExtractBinaryFromTarGz(archivePath, destPath string) error {
	return ExtractBinaryForFrontend(archivePath, "kaset", destPath)
}

// ExtractBinaryForFrontend extracts bin/<frontend> (or <frontend>) from a verified Linux release archive.
func ExtractBinaryForFrontend(archivePath, frontend, destPath string) error {
	if frontend == "" {
		frontend = "kaset"
	}
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return i18n.Errorf("update.archive_open", err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	wantBin := filepath.Join("bin", frontend)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return i18n.Errorf("update.tar_read", err)
		}
		clean := filepath.Clean(hdr.Name)
		if hdr.Typeflag == tar.TypeReg && (clean == wantBin || clean == frontend) {
			if hdr.Size <= 0 || hdr.Size > 128<<20 {
				return i18n.Err("update.binary_size_invalid")
			}
			out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(out, io.LimitReader(tr, hdr.Size))
			closeErr := out.Close()
			if copyErr != nil {
				return copyErr
			}
			return closeErr
		}
	}
	return i18n.Err("update.binary_not_found")
}

// VerifyExecutable runs the candidate binary with --version to confirm it launches cleanly.
func VerifyExecutable(ctx context.Context, binPath string) error {
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(checkCtx, binPath, "--version").CombinedOutput()
	if err != nil {
		return i18n.Errorf("update.binary_verify", err, strings.TrimSpace(string(out)))
	}
	return nil
}
