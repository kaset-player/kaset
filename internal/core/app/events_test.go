package app

import (
	"context"
	"testing"
)

func TestDownloadEventsEmitsCompletionOverChannel(t *testing.T) {
	svc := New(nil)
	events := make(chan DownloadEvent, 4)
	_, err := svc.DownloadEvents(context.Background(), "not-a-valid-video-id-!!!", "", events)
	if err == nil {
		t.Fatal("expected error for invalid video ID")
	}
	select {
	case ev := <-events:
		if !ev.Done || ev.Err == nil {
			t.Fatalf("expected terminal error event, got %+v", ev)
		}
	default:
		t.Fatal("expected DownloadEvent on channel")
	}
}
