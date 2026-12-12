//go:build windows

package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// CleanupOldBinary removes the previous .old executable left behind by a Windows self-update.
func CleanupOldBinary(exePath string) {
	if exePath == "" {
		return
	}
	_ = os.Remove(exePath + ".old")
}

// ApplyBinary replaces targetPath on Windows by renaming the running binary to .old first.
func ApplyBinary(ctx context.Context, targetPath, newBinaryPath string) error {
	if err := VerifyExecutable(ctx, newBinaryPath); err != nil {
		return err
	}
	dir := filepath.Dir(targetPath)
	staged, err := os.CreateTemp(dir, ".kaset-update-*.exe")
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
	closeErr := staged.Close()
	if copyErr != nil || closeErr != nil {
		return fmt.Errorf("yeni ikili kopyalanamadı")
	}

	oldPath := targetPath + ".old"
	_ = os.Remove(oldPath)
	if err := os.Rename(targetPath, oldPath); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return ErrPermission
		}
		return fmt.Errorf("mevcut ikili taşınamadı: %w", err)
	}
	if err := os.Rename(stagedPath, targetPath); err != nil {
		_ = os.Rename(oldPath, targetPath)
		return fmt.Errorf("yeni ikili yerleştirilemedi: %w", err)
	}
	if err := VerifyExecutable(ctx, targetPath); err != nil {
		_ = os.Remove(targetPath)
		_ = os.Rename(oldPath, targetPath)
		return fmt.Errorf("güncelleme sonrası doğrulama başarısız, geri alındı: %w", err)
	}
	return nil
}
