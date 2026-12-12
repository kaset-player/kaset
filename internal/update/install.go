package update

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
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
var ErrPermission = errors.New("hedef ikiliye yazma izni yok")

// DetectInstallKind classifies the running executable's installation mode.
func DetectInstallKind(exePath, ver string) InstallKind {
	if strings.EqualFold(strings.TrimSpace(ver), "dev") || ver == "" {
		return InstallDev
	}
	clean := filepath.Clean(exePath)
	if runtime.GOOS == "windows" {
		return InstallWindowsUser
	}
	if clean == "/usr/bin/kaset" {
		return InstallArchPacman
	}
	if strings.HasPrefix(clean, "/usr/local/") || strings.HasPrefix(clean, "/opt/") {
		return InstallPortableSystem
	}
	return InstallPortableUser
}

// InstallHint returns a Turkish update instruction tailored to kind.
func InstallHint(kind InstallKind) string {
	switch kind {
	case InstallPortableSystem:
		return "sudo kaset update"
	case InstallPortableUser:
		return "kaset update"
	case InstallWindowsUser:
		return "kaset update (veya yeni Kaset-Setup kurucusu)"
	case InstallArchPacman:
		return "Arch paketi pacman ile yönetilir; yeni PKGBUILD veya taşınabilir arşiv ile güncelle"
	default:
		return "kaynak sürüm (dev); git pull && make build ile güncelle"
	}
}

// CurrentPlatformKey returns the manifest artifact key for this OS/architecture.
func CurrentPlatformKey() string {
	return runtime.GOOS + "-" + runtime.GOARCH
}

// DownloadAndVerify downloads an artifact and its .sig file, verifying exact size, SHA-256, and Ed25519 signature.
func DownloadAndVerify(ctx context.Context, art Artifact, keys []ed25519.PublicKey, client *http.Client, allowLocal bool, destDir string) (string, error) {
	if !AllowedDownloadURL(art.URL, allowLocal) {
		return "", ErrDisallowedURL
	}
	if art.Size <= 0 || art.Size > 128<<20 || len(art.SHA256) != 64 {
		return "", fmt.Errorf("geçersiz paket bilgisi")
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
		return "", fmt.Errorf("paket indirilemedi: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("paket indirme HTTP %d döndürdü", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, art.Size+1))
	if err != nil {
		return "", fmt.Errorf("paket okunamadı: %w", err)
	}
	if int64(len(data)) != art.Size {
		return "", fmt.Errorf("paket boyutu eşleşmiyor (%d != %d)", len(data), art.Size)
	}
	sum := sha256.Sum256(data)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), art.SHA256) {
		return "", fmt.Errorf("paket SHA-256 özeti eşleşmiyor")
	}
	sigData, err := fetchBytes(ctx, client, art.URL+".sig", 4096)
	if err != nil {
		return "", fmt.Errorf("paket imzası alınamadı: %w", err)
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
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("arşiv açılamadı: %w", err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("tar okuma hatası: %w", err)
		}
		clean := filepath.Clean(hdr.Name)
		if hdr.Typeflag == tar.TypeReg && (clean == "bin/kaset" || clean == "kaset") {
			if hdr.Size <= 0 || hdr.Size > 128<<20 {
				return fmt.Errorf("ikili boyutu geçersiz")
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
	return fmt.Errorf("arşivde bin/kaset bulunamadı")
}

// VerifyExecutable runs the candidate binary with --version to confirm it launches cleanly.
func VerifyExecutable(ctx context.Context, binPath string) error {
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(checkCtx, binPath, "--version").CombinedOutput()
	if err != nil {
		return fmt.Errorf("yeni ikili doğrulanamadı: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}
