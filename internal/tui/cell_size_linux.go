package tui

import "golang.org/x/sys/unix"

func cellSize(fd uintptr) (int, int) {
	cellWidth, cellHeight := 8, 16
	if size, err := unix.IoctlGetWinsize(int(fd), unix.TIOCGWINSZ); err == nil &&
		size.Col > 0 && size.Row > 0 && size.Xpixel >= size.Col && size.Ypixel >= size.Row {
		cellWidth = min(int(size.Xpixel/size.Col), 32)
		cellHeight = min(int(size.Ypixel/size.Row), 64)
	}
	return cellWidth, cellHeight
}
