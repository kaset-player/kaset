package i18n

import (
	"regexp"
	"slices"
	"testing"
)

var formatVerbRe = regexp.MustCompile(`%(?:\[\d+\])?[-+# 0]*\*?(?:\d+|\*)?(?:\.(?:\d+|\*))?[vTtbcdoOqxXUeEfFgGsp%]`)

func extractPlaceholders(s string) []string {
	matches := formatVerbRe.FindAllString(s, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if m == "%%" {
			continue
		}
		out = append(out, m)
	}
	return out
}

func TestLocaleKeyAndPlaceholderParity(t *testing.T) {
	baseKeys := Keys(DefaultLanguage)
	if len(baseKeys) == 0 {
		t.Fatal("default locale has no keys")
	}
	langs := AvailableLanguages()
	if !slices.Contains(langs, "en") || !slices.Contains(langs, "tr") {
		t.Fatalf("expected en and tr in AvailableLanguages, got %v", langs)
	}

	for _, lang := range langs {
		if lang == DefaultLanguage {
			continue
		}
		gotKeys := Keys(lang)
		for _, k := range baseKeys {
			if _, ok := Raw(lang, k); !ok {
				t.Errorf("locale %q is missing key %q", lang, k)
			}
		}
		for _, k := range gotKeys {
			if _, ok := Raw(DefaultLanguage, k); !ok {
				t.Errorf("locale %q has extra key %q not in %q", lang, k, DefaultLanguage)
			}
		}
		for _, k := range baseKeys {
			enVal, _ := Raw(DefaultLanguage, k)
			trVal, ok := Raw(lang, k)
			if !ok {
				continue
			}
			enPh := extractPlaceholders(enVal)
			trPh := extractPlaceholders(trVal)
			if !slices.Equal(enPh, trPh) {
				t.Errorf("placeholder mismatch for key %q: en=%v %s=%v", k, enPh, lang, trPh)
			}
		}
	}
}

func TestDetectAndFallback(t *testing.T) {
	cases := []struct {
		name               string
		lcAll, lcMsg, lang string
		want               string
	}{
		{"LC_ALL takes priority", "tr_TR.UTF-8", "en_US.UTF-8", "en_US.UTF-8", "tr"},
		{"LC_MESSAGES over LANG", "", "tr_TR.UTF-8", "en_US.UTF-8", "tr"},
		{"LANG used when others empty", "", "", "tr.UTF-8", "tr"},
		{"English explicit", "", "", "en_US.UTF-8", "en"},
		{"Unsupported falls back to en", "", "", "de_DE.UTF-8", "en"},
		{"POSIX falls back to en", "C.UTF-8", "", "", "en"},
		{"Empty falls back to en", "", "", "", "en"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("LC_ALL", tc.lcAll)
			t.Setenv("LC_MESSAGES", tc.lcMsg)
			t.Setenv("LANG", tc.lang)
			if got := Detect(); got != tc.want {
				t.Fatalf("Detect() = %q, want %q", got, tc.want)
			}
		})
	}

	// Missing key in selected language falls back to English, then key itself.
	Set("tr")
	defer Set("en")
	if got := T("nonexistent.key"); got != "nonexistent.key" {
		t.Fatalf("missing key fallback = %q, want nonexistent.key", got)
	}
}

func TestSetAndNormalizeTag(t *testing.T) {
	if got := NormalizeTag("tr_TR.UTF-8@euro"); got != "tr" {
		t.Fatalf("NormalizeTag = %q, want tr", got)
	}
	if got := NormalizeTag("en-US"); got != "en" {
		t.Fatalf("NormalizeTag = %q, want en", got)
	}
	if got := NormalizeTag("POSIX"); got != "" {
		t.Fatalf("NormalizeTag(POSIX) = %q, want empty", got)
	}

	if got := Set("tr"); got != "tr" || Current() != "tr" {
		t.Fatalf("Set(tr) = %q, Current() = %q", got, Current())
	}
	if got := Set("fr"); got != "en" || Current() != "en" {
		t.Fatalf("Set(fr) = %q, want en fallback", got)
	}
}
