//go:build !windows

package i18n

import "os"

func detectSystemLocales() []string {
	return []string{
		os.Getenv("LC_ALL"),
		os.Getenv("LC_MESSAGES"),
		os.Getenv("LANG"),
	}
}
