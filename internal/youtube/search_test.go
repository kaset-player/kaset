package youtube

import (
	"context"
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"
)

type runnerFunc func(context.Context, ...string) ([]byte, error)

func (f runnerFunc) Run(ctx context.Context, args ...string) ([]byte, error) {
	return f(ctx, args...)
}

func TestSearch(t *testing.T) {
	data, err := os.ReadFile("testdata/search_flat.json")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	client := New(runnerFunc(func(gotCtx context.Context, args ...string) ([]byte, error) {
		want := []string{"--ignore-config", "-J", "--flat-playlist", "--", "ytsearch3:-test"}
		if gotCtx != ctx || !slices.Equal(args, want) {
			t.Fatalf("runner received unexpected context or arguments: %v", args)
		}
		return data, nil
	}))
	got, err := client.Search(ctx, " -test ", 3)
	if err != nil {
		t.Fatal(err)
	}
	want := []Result{
		{
			ID: "C64IB36LzCQ", Artist: "8K Earth", Duration: 5716,
			Title:     "OLED TEST Dolby Vision HDR Video | 16K 120fps for 8K Video • 4K Video Ultra HD TVs",
			URL:       "https://www.youtube.com/watch?v=C64IB36LzCQ",
			Thumbnail: "https://i.ytimg.com/vi/C64IB36LzCQ/hq720_custom_3.jpg",
		},
		{ID: "second", Artist: "Kanal", Title: "İkinci sonuç", URL: "https://www.youtube.com/watch?v=second"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Search returned %+v, want %+v", got, want)
	}
}

func TestSearchErrors(t *testing.T) {
	for _, tc := range []struct {
		name     string
		response string
		runErr   error
	}{
		{name: "invalid JSON", response: "{"},
		{name: "canceled", runErr: context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := New(runnerFunc(func(context.Context, ...string) ([]byte, error) {
				return []byte(tc.response), tc.runErr
			}))
			_, err := client.Search(t.Context(), "test", 1)
			if err == nil || (tc.runErr != nil && !errors.Is(err, tc.runErr)) {
				t.Fatalf("unexpected search error: %v", err)
			}
		})
	}
}
