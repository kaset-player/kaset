//go:build windows

package update

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/kaset-player/kaset/internal/core/i18n"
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
		return i18n.Errorf("update.target_dir_write", err)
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
		return i18n.Err("update.binary_copy")
	}

	oldPath := targetPath + ".old"
	_ = os.Remove(oldPath)
	if err := os.Rename(targetPath, oldPath); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return ErrPermission
		}
		return i18n.Errorf("update.binary_move_old", err)
	}
	if err := os.Rename(stagedPath, targetPath); err != nil {
		_ = os.Rename(oldPath, targetPath)
		return i18n.Errorf("update.binary_place_new", err)
	}
	if err := VerifyExecutable(ctx, targetPath); err != nil {
		_ = os.Remove(targetPath)
		_ = os.Rename(oldPath, targetPath)
		return i18n.Errorf("update.post_verify_rollback", err)
	}
	return nil
}
