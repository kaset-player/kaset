package mpris

import (
	"context"
	"testing"
)

func TestBusNameAndConfigPerFrontend(t *testing.T) {
	for _, tc := range []struct {
		in           string
		identity     string
		wantBus      string
		wantIdentity string
		wantErr      bool
	}{
		{"kaset", "kaset", "org.mpris.MediaPlayer2.kaset", "kaset", false},
		{"kaset-gui", "Kaset GUI", "org.mpris.MediaPlayer2.kaset-gui", "Kaset GUI", false},
		{"org.mpris.MediaPlayer2.kaset-gui", "", "org.mpris.MediaPlayer2.kaset-gui", "kaset-gui", false},
		{"", "", "", "", true},
		{"123bad", "", "", "", true},
		{"bad/name", "", "", "", true},
	} {
		cfg, err := normalizeConfig(Config{BusName: tc.in, Identity: tc.identity})
		if tc.wantErr {
			if err == nil {
				t.Fatalf("normalizeConfig(%q) unexpectedly succeeded: %+v", tc.in, cfg)
			}
			continue
		}
		if err != nil {
			t.Fatalf("normalizeConfig(%q) failed: %v", tc.in, err)
		}
		if cfg.BusName != tc.wantBus || cfg.Identity != tc.wantIdentity {
			t.Fatalf("normalizeConfig(%q) = %+v, want bus=%q identity=%q", tc.in, cfg, tc.wantBus, tc.wantIdentity)
		}
	}

	// Without DBUS_SESSION_BUS_ADDRESS, Start validates Config and returns (nil, nil).
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	if srv, err := Start(context.Background(), Config{}, func(Action) {}); err == nil || srv != nil {
		t.Fatalf("expected validation error for empty MPRIS config, got srv=%v err=%v", srv, err)
	}
	if srv, err := Start(context.Background(), Config{BusName: "kaset-gui", Identity: "Kaset GUI"}, func(Action) {}); err != nil || srv != nil {
		t.Fatalf("expected clean no-op when session bus unset, got srv=%v err=%v", srv, err)
	}
}
