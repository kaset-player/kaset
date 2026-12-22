package youtube

import (
	"context"
	"slices"
	"testing"
)

type fakeExternalRunner struct {
	args []string
	out  []byte
	err  error
}

func (f *fakeExternalRunner) Run(_ context.Context, args ...string) ([]byte, error) {
	f.args = append([]string(nil), args...)
	return f.out, f.err
}

func TestSimulateExternalNeverPassesCookiesAndRejectsUnsafeSchemes(t *testing.T) {
	ctx := context.Background()

	runner := &fakeExternalRunner{
		out: []byte(`{"id":"1","title":"Clip","webpage_url":"https://example.com/watch","url":"https://cdn.example.com/v.mp4"}`),
	}
	client := New(runner)
	finalURL, err := client.SimulateExternal(ctx, "https://example.com/watch")
	if err != nil {
		t.Fatalf("SimulateExternal failed: %v", err)
	}
	if finalURL != "https://example.com/watch" {
		t.Fatalf("unexpected finalURL: %q", finalURL)
	}
	if slices.Contains(runner.args, "--cookies-from-browser") || !slices.Contains(runner.args, "--ignore-config") || !slices.Contains(runner.args, "--simulate") {
		t.Fatalf("unexpected yt-dlp args: %v", runner.args)
	}

	for _, tc := range []struct {
		name string
		json string
	}{
		{"file stream", `{"webpage_url":"https://example.com/v","url":"file:///etc/passwd"}`},
		{"ftp redirect", `{"webpage_url":"ftp://example.com/v","url":"https://cdn.example.com/v.mp4"}`},
		{"unsafe format", `{"webpage_url":"https://example.com/v","formats":[{"url":"file:///tmp/x"}]}`},
		{"playlist only", `{"webpage_url":"https://example.com/list","entries":[{"id":"a"}]}`},
		{"no stream", `{"webpage_url":"https://example.com/empty"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := New(&fakeExternalRunner{out: []byte(tc.json)})
			if _, err := c.SimulateExternal(ctx, "https://example.com/v"); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
