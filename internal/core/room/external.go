package room

import (
	"context"
	"net"
	"net/url"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// ValidateExternalHost verifies that an external URL resolves only to public IP addresses.
func ValidateExternalHost(ctx context.Context, input string) error {
	return validateExternalHostWith(ctx, input, net.DefaultResolver.LookupIPAddr)
}

func validateExternalHostWith(ctx context.Context, input string, lookup func(context.Context, string) ([]net.IPAddr, error)) error {
	if _, err := ExternalTrack(input); err != nil {
		return err
	}
	u, err := url.Parse(input)
	if err != nil {
		return i18n.Err("room.external_invalid")
	}
	addrs, err := lookup(ctx, u.Hostname())
	if err != nil || len(addrs) == 0 {
		return i18n.Err("room.external_dns")
	}
	for _, addr := range addrs {
		if !isPublicIP(addr.IP) {
			return i18n.Err("room.external_private_ip")
		}
	}
	return nil
}

func isPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
		// Reject CGNAT 100.64.0.0/10 in addition to RFC1918 and loopback/link-local.
		if ip[0] == 100 && ip[1] >= 64 && ip[1] <= 127 {
			return false
		}
	}
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() &&
		!ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() && !ip.IsMulticast() && !ip.IsUnspecified()
}
