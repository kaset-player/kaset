package youtube

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestRoomPlaylistResolution(t *testing.T) {
	for _, tc := range []struct {
		name, browser, response string
		firstErr                error
		retry, cancel           bool
		wantErr                 error
	}{
		{name: "public", browser: "firefox", response: `{"entries":[{"id":"aaaaaaaaaaa","title":"İlk"},{"id":"bbbbbbbbbbb","title":"Son"}]}`},
		{name: "private", browser: "firefox", firstErr: errors.New("YouTube said: The playlist does not exist."), response: `{"entries":[{"id":"aaaaaaaaaaa","title":"İlk"},{"id":"bbbbbbbbbbb","title":"Son"}]}`, retry: true},
		{name: "too large", browser: "firefox", response: `{"entries":[null,null,null]}`, wantErr: ErrPlaylistTooLarge},
		{name: "canceled", browser: "firefox", firstErr: errors.New("playlist is private"), cancel: true, wantErr: context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var calls [][]string
			client := New(runnerFunc(func(_ context.Context, args ...string) ([]byte, error) {
				calls = append(calls, slices.Clone(args))
				if len(calls) == 1 && tc.firstErr != nil {
					if tc.cancel {
						cancel()
					}
					return nil, tc.firstErr
				}
				return []byte(tc.response), nil
			}))
			list, err := client.RoomPlaylist(ctx, "PLsynthetic1", tc.browser, 2)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error %v, want %v", err, tc.wantErr)
			}
			want := []string{"--ignore-config", "--no-cache-dir", "--flat-playlist", "--playlist-end", "3", "-J"}
			const address = "https://www.youtube.com/playlist?list=PLsynthetic1"
			if len(calls) == 0 || !slices.Equal(calls[0], append(slices.Clone(want), "--", address)) {
				t.Fatalf("first call: %v", calls)
			}
			if tc.retry {
				if len(calls) != 2 || !slices.Equal(calls[1], append(want, "--cookies-from-browser", tc.browser, "--", address)) {
					t.Fatalf("retry: %v", calls)
				}
			} else if len(calls) != 1 {
				t.Fatalf("unexpected retry: %v", calls)
			}
			if err == nil && (len(list.Entries) != 2 || list.Entries[0].ID != "aaaaaaaaaaa" || list.Entries[1].ID != "bbbbbbbbbbb") {
				t.Fatalf("incorrect order: %+v", list.Entries)
			}
		})
	}
}
