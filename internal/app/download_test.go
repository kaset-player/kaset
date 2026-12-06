package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
)

type downloadTestRunner func(context.Context, ...string) ([]byte, error)

func (r downloadTestRunner) Run(ctx context.Context, args ...string) ([]byte, error) {
	return r(ctx, args...)
}

func TestDownloadBrowserFallback(t *testing.T) {
	for _, tc := range []struct {
		name, diagnostic, browser string
		cancel, retry             bool
	}{
		{"age restriction", "Sign in to confirm your age", "firefox:default-release", false, true},
		{"private video", "This video is private", "firefox", false, true},
		{"disabled", "Sign in to confirm your age", "", false, false},
		{"generic forbidden", "HTTP Error 403: Forbidden", "firefox", false, false},
		{"bot verification", "Sign in to confirm you're not a bot", "firefox", false, false},
		{"canceled", "Sign in to confirm your age", "firefox", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			const url = "https://www.youtube.com/watch?v=-JdkeI1xDJk"
			retryError := errors.New("retry failed")
			var calls [][]string
			runner := downloadTestRunner(func(_ context.Context, args ...string) ([]byte, error) {
				calls = append(calls, slices.Clone(args))
				if len(calls) > 1 {
					return nil, retryError
				}
				if tc.cancel {
					cancel()
				}
				return nil, errors.New(tc.diagnostic)
			})
			_, err := fetchDownload(ctx, runner, t.TempDir(), url, "opus", tc.browser)
			if err == nil || len(calls) == 0 || slices.Contains(calls[0], "--cookies-from-browser") {
				t.Fatalf("unexpected first attempt: %v, %v", calls, err)
			}
			if !tc.retry {
				if len(calls) != 1 {
					t.Fatalf("got %d attempts, want 1", len(calls))
				}
				return
			}
			if len(calls) != 2 || !errors.Is(err, retryError) {
				t.Fatalf("got %d attempts and error %v", len(calls), err)
			}
			first, second := calls[0], calls[1]
			if !slices.Equal(second[len(second)-4:], []string{"--cookies-from-browser", tc.browser, "--", url}) {
				t.Fatalf("incorrect retry arguments: %v", second)
			}
			if filepath.Dir(first[slices.Index(first, "--output")+1]) == filepath.Dir(second[slices.Index(second, "--output")+1]) {
				t.Fatal("retry shared first attempt's staging directory")
			}
		})
	}
}
