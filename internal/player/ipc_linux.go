package player

import (
	"context"
	"net"
	"time"
)

const (
	ipcStartupTimeout = 5 * time.Second
	mpvProgram        = "mpv"
)

func ipcAddress(path string) string { return path }

func dialIPC(ctx context.Context, address string, _ int) (ipcConn, error) {
	var dialer net.Dialer
	return dialer.DialContext(ctx, "unix", address)
}
