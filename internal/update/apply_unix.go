//go:build !windows

package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// CleanupOldBinary removes stale .old artifacts on platforms that need it (no-op on Unix).
func CleanupOldBinary(string) {}

// ApplyBinary atomically replaces targetPath with newBinaryPath after verifying --version,
// keeping targetPath.prev as a rollback backup.
func ApplyBinary(ctx context.Context, targetPath, newBinaryPath string) error {
	if err := VerifyExecutable(ctx, newBinaryPath); err != nil {
		return err
	}
	dir := filepath.Dir(targetPath)
	staged, err := os.CreateTemp(dir, ".kaset-update-*")
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return ErrPermission
		}
		return fmt.Errorf("hedef dizine yazılamadı: %w", err)
	}
	stagedPath := staged.Name()
	defer func() { _ = os.Remove(stagedPath) }()

	src, err := os.Open(newBinaryPath)
	if err != nil {
		_ = staged.Close()
		return err
	}
	_, copyErr := io.Copy(staged, src)
	_ = src.Close()
	chmodErr := staged.Chmod(0o755)
	closeErr := staged.Close()
	if copyErr != nil || chmodErr != nil || closeErr != nil {
		return fmt.Errorf("yeni ikili kopyalanamadı")
	}

	prevPath := targetPath + ".prev"
	_ = os.Remove(prevPath)
	if err := os.Link(targetPath, prevPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		if errors.Is(err, os.ErrPermission) {
			return ErrPermission
		}
		// Fallback if hardlink unsupported: copy current binary to .prev.
		_ = copyFile(targetPath, prevPath, 0o755)
	}
	if err := os.Rename(stagedPath, targetPath); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return ErrPermission
		}
		return fmt.Errorf("ikili değiştirilemedi: %w", err)
	}
	if err := VerifyExecutable(ctx, targetPath); err != nil {
		_ = os.Rename(prevPath, targetPath)
		return fmt.Errorf("güncelleme sonrası doğrulama başarısız, geri alındı: %w", err)
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}
