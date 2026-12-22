package room

import (
	"context"
	"net"
	"testing"
)

func TestValidateExternalHostWithDNS(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		ip   string
		want bool
	}{
		{"public v4", "93.184.216.34", true},
		{"public v6", "2606:2800:220:1:248:1893:25c8:1946", true},
		{"loopback v4", "127.0.0.1", false},
		{"private 10", "10.0.0.5", false},
		{"private 192", "192.168.1.10", false},
		{"private 172", "172.16.0.1", false},
		{"cgnat", "100.64.0.1", false},
		{"link local", "169.254.169.254", false},
		{"loopback v6", "::1", false},
		{"ula v6", "fc00::1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateExternalHostWith(ctx, "https://example.com/watch", func(context.Context, string) ([]net.IPAddr, error) {
				return []net.IPAddr{{IP: net.ParseIP(tc.ip)}}, nil
			})
			if (err == nil) != tc.want {
				t.Fatalf("validateExternalHostWith(%s) err = %v, want ok=%t", tc.ip, err, tc.want)
			}
		})
	}
}
