//go:build windows

package i18n

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procGetUserDefaultLocale = kernel32.NewProc("GetUserDefaultLocaleName")
	constLocaleNameMaxLength = 85
)

func detectSystemLocales() []string {
	var out []string
	if err := procGetUserDefaultLocale.Find(); err == nil {
		buf := make([]uint16, constLocaleNameMaxLength)
		r1, _, _ := procGetUserDefaultLocale.Call(
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
		)
		if r1 > 0 {
			out = append(out, syscall.UTF16ToString(buf[:r1]))
		}
	}
	out = append(out,
		os.Getenv("LC_ALL"),
		os.Getenv("LC_MESSAGES"),
		os.Getenv("LANG"),
	)
	return out
}
