package config

import (
	"context"
	"testing"
)

func TestTrustedExternalMediaPersistence(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ctx := context.Background()

	trusted, err := IsTrustedExternalMedia("https://example.com/v1")
	if err != nil || trusted {
		t.Fatalf("unexpected initial trust state: trusted=%t err=%v", trusted, err)
	}
	if err := TrustExternalMedia(ctx, "https://example.com/v1"); err != nil {
		t.Fatalf("TrustExternalMedia failed: %v", err)
	}
	if err := TrustExternalMedia(ctx, "https://example.com/v2"); err != nil {
		t.Fatalf("TrustExternalMedia second failed: %v", err)
	}
	if err := TrustExternalMedia(ctx, "https://example.com/v1"); err != nil {
		t.Fatalf("TrustExternalMedia dedupe failed: %v", err)
	}
	list, err := TrustedExternalMedia()
	if err != nil {
		t.Fatalf("TrustedExternalMedia failed: %v", err)
	}
	if len(list) != 2 || list[0] != "https://example.com/v2" || list[1] != "https://example.com/v1" {
		t.Fatalf("unexpected trusted list: %v", list)
	}
	if ok, err := IsTrustedExternalMedia("https://example.com/v1"); err != nil || !ok {
		t.Fatalf("expected v1 to be trusted, got ok=%t err=%v", ok, err)
	}

	if err := ReplaceTrustedExternalMedia(ctx, "https://example.com/v1", "https://example.com/v3"); err != nil {
		t.Fatalf("ReplaceTrustedExternalMedia failed: %v", err)
	}
	list, err = TrustedExternalMedia()
	if err != nil || len(list) != 2 || list[0] != "https://example.com/v2" || list[1] != "https://example.com/v3" {
		t.Fatalf("unexpected list after replace: %v err=%v", list, err)
	}

	if err := UntrustExternalMedia(ctx, "https://example.com/v2"); err != nil {
		t.Fatalf("UntrustExternalMedia failed: %v", err)
	}
	list, err = TrustedExternalMedia()
	if err != nil || len(list) != 1 || list[0] != "https://example.com/v3" {
		t.Fatalf("unexpected list after untrust: %v err=%v", list, err)
	}

	if err := ClearTrustedExternalMedia(ctx); err != nil {
		t.Fatalf("ClearTrustedExternalMedia failed: %v", err)
	}
	list, err = TrustedExternalMedia()
	if err != nil || len(list) != 0 {
		t.Fatalf("expected empty list after clear, got %v err=%v", list, err)
	}
}
