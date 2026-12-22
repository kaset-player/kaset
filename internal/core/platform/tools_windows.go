package platform

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ConfigureToolPath prepends bundled tools and discovers standard WinGet / MPV directories on Windows.
func ConfigureToolPath() {
	paths := filepath.SplitList(os.Getenv("PATH"))
	if executable, err := os.Executable(); err == nil {
		bundled := filepath.Join(filepath.Dir(executable), "tools")
		if info, err := os.Stat(bundled); err == nil && info.IsDir() {
			paths = append([]string{bundled}, paths...)
		}
	}
	for _, candidate := range []struct{ base, folder string }{
		{"LOCALAPPDATA", filepath.Join("Microsoft", "WinGet", "Links")},
		{"ProgramFiles", "MPV Player"},
		{"ProgramW6432", "MPV Player"},
	} {
		base := os.Getenv(candidate.base)
		if !filepath.IsAbs(base) {
			continue
		}
		path := filepath.Join(base, candidate.folder)
		if slices.ContainsFunc(paths, func(existing string) bool { return strings.EqualFold(existing, path) }) {
			continue
		}
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			paths = append(paths, path)
		}
	}
	_ = os.Setenv("PATH", strings.Join(paths, string(os.PathListSeparator)))
}
