package player

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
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
		return nil, fmt.Errorf("Windows named pipe açılamadı: %w", err)
	}
	var peer uint32
	if err := windows.GetNamedPipeServerProcessId(handle, &peer); err != nil {
		_ = windows.CloseHandle(handle)
		return nil, fmt.Errorf("Windows named pipe süreci doğrulanamadı: %w", err)
	}
	if peer != uint32(pid) {
		_ = windows.CloseHandle(handle)
		return nil, fmt.Errorf("mpv IPC bağlantısı beklenen sürece ait değil")
	}
	return os.NewFile(uintptr(handle), address), nil
}
