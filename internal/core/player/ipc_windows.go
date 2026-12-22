package player

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

const (
	ipcStartupTimeout = 15 * time.Second
	mpvProgram        = "mpv.exe"
)

func ipcAddress(path string) string {
	return `\\.\pipe\kaset-` + filepath.Base(filepath.Dir(path))
}

func dialIPC(ctx context.Context, address string, pid int) (ipcConn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(address)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
	if err != nil {
		return nil, i18n.Errorf("player.win_pipe_open", err)
	}
	var peer uint32
	if err := windows.GetNamedPipeServerProcessId(handle, &peer); err != nil {
		_ = windows.CloseHandle(handle)
		return nil, i18n.Errorf("player.win_pipe_verify", err)
	}
	if peer != uint32(pid) {
		_ = windows.CloseHandle(handle)
		return nil, i18n.Err("player.win_pipe_mismatch")
	}
	return os.NewFile(uintptr(handle), address), nil
}
