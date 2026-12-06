package room

import (
	"context"
	"fmt"
	"net"
	"net/url"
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
		return fmt.Errorf("harici bağlantı geçersiz")
	}
	addrs, err := lookup(ctx, u.Hostname())
	if err != nil || len(addrs) == 0 {
		return fmt.Errorf("harici bağlantının adresi çözümlenemedi")
	}
	for _, addr := range addrs {
		if !isPublicIP(addr.IP) {
			return fmt.Errorf("harici bağlantı yerel veya özel bir ağ adresine çözümlenemez")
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
