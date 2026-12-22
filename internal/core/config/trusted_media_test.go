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
}
