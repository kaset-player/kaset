package app

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

func reserveRoomLock() (func(), error) {
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("oda oturum kilidi: %w", err)
	}
	if err := unix.Bind(fd, &unix.SockaddrUnix{Name: "@kaset-room-session-v1"}); err != nil {
		_ = unix.Close(fd)
		if errors.Is(err, unix.EADDRINUSE) {
			return nil, ErrRoomSessionActive
		}
		return nil, fmt.Errorf("oda oturum kilidi: %w", err)
	}
	return func() { _ = unix.Close(fd) }, nil
}
