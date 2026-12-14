// Package i18n provides embedded localization catalogs and runtime language switching.
package i18n

import (
	"embed"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
)

// DefaultLanguage is the fallback language when detection fails or a key is missing.
const DefaultLanguage = "en"

//go:embed locales/*.toml
var localeFS embed.FS

var (
	mu       sync.RWMutex
	catalogs map[string]map[string]string
	avail    []string
	active   = DefaultLanguage
)

func init() {
	catalogs = make(map[string]map[string]string)
	entries, err := fs.ReadDir(localeFS, "locales")
	if err != nil {
		panic(fmt.Errorf("i18n: read embedded locales: %w", err))
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".toml") {
			continue
		}
		lang := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		data, err := localeFS.ReadFile("locales/" + entry.Name())
		if err != nil {
			panic(fmt.Errorf("i18n: read locale %s: %w", lang, err))
		}
		var raw map[string]any
		if err := toml.Unmarshal(data, &raw); err != nil {
			panic(fmt.Errorf("i18n: parse locale %s: %w", lang, err))
		}
		flat := make(map[string]string)
		flatten("", raw, flat)
		catalogs[lang] = flat
		avail = append(avail, lang)
	}
	sort.Strings(avail)
	Set("auto")
}

func flatten(prefix string, src map[string]any, dst map[string]string) {
	for k, v := range src {
		full := k
		if prefix != "" {
			full = prefix + "." + k
		}
		switch val := v.(type) {
		case string:
			dst[full] = val
		case map[string]any:
			flatten(full, val, dst)
		default:
			panic(fmt.Errorf("i18n: unsupported value type for key %q: %T", full, v))
		}
	}
}

// AvailableLanguages returns all embedded language codes in sorted order.
func AvailableLanguages() []string {
	return slices.Clone(avail)
}

// Supported reports whether lang is an available embedded language code.
func Supported(lang string) bool {
	_, ok := catalogs[strings.ToLower(strings.TrimSpace(lang))]
	return ok
}

// NormalizeTag converts a POSIX or BCP-47 locale identifier (such as "tr_TR.UTF-8"
// or "en-US") into a base two-letter language tag, or "" for C/POSIX/empty values.
func NormalizeTag(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if i := strings.IndexAny(s, ".@"); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexAny(s, "_-"); i >= 0 {
		s = s[:i]
	}
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || s == "c" || s == "posix" {
		return ""
	}
	return s
}

// Detect returns the best supported language for the current OS environment,
// falling back to DefaultLanguage ("en").
func Detect() string {
	for _, candidate := range detectSystemLocales() {
		tag := NormalizeTag(candidate)
		if tag != "" && Supported(tag) {
			return tag
		}
	}
	return DefaultLanguage
}

// Set activates lang ("auto" or a supported language code).
// Unsupported values fall back to DefaultLanguage ("en").
// Returns the resolved active language code.
func Set(lang string) string {
	norm := strings.ToLower(strings.TrimSpace(lang))
	resolved := DefaultLanguage
	switch {
	case norm == "" || norm == "auto":
		resolved = Detect()
	case Supported(norm):
		resolved = norm
	default:
		if tag := NormalizeTag(norm); tag != "" && Supported(tag) {
			resolved = tag
		}
	}
	mu.Lock()
	active = resolved
	mu.Unlock()
	return resolved
}

// Current returns the currently active language code.
func Current() string {
	mu.RLock()
	lang := active
	mu.RUnlock()
	return lang
}

// T looks up key in the active language, falling back to English and finally the key itself.
// When args are provided, the template is formatted with fmt.Sprintf.
func T(key string, args ...any) string {
	mu.RLock()
	lang := active
	mu.RUnlock()

	tmpl, ok := catalogs[lang][key]
	if !ok {
		tmpl, ok = catalogs[DefaultLanguage][key]
	}
	if !ok {
		tmpl = key
	}
	if len(args) == 0 {
		return tmpl
	}
	return fmt.Sprintf(tmpl, args...)
}

// Raw returns the unformatted template for a specific language and key.
func Raw(lang, key string) (string, bool) {
	m, ok := catalogs[lang]
	if !ok {
		return "", false
	}
	v, ok := m[key]
	return v, ok
}

// Keys returns all keys defined in lang in sorted order.
func Keys(lang string) []string {
	m := catalogs[lang]
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

type localizedError string

func (e localizedError) Error() string { return T(string(e)) }

// Err returns a sentinel error whose message is resolved dynamically via T(key).
func Err(key string) error { return localizedError(key) }

// Errorf formats a localized error with fmt.Errorf so %w wrapping is preserved.
func Errorf(key string, args ...any) error {
	return fmt.Errorf(T(key), args...)
}
