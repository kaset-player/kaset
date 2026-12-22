package app

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
)

func reserveRoomLock() (func(), error) {
	name, err := windows.UTF16PtrFromString(`Global\KasetRoomSessionV1`)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		_ = windows.CloseHandle(handle)
		return nil, ErrRoomSessionActive
	}
	if err != nil {
		return nil, fmt.Errorf("oda oturum kilidi: %w", err)
	}
	return func() { _ = windows.CloseHandle(handle) }, nil
}
