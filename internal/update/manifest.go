// Package update checks, verifies, and applies signed Kaset releases.
package update

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	protocol "github.com/kaset-player/kaset-protocol"
)

// DefaultManifestURL is the official published Kaset client release manifest.
const DefaultManifestURL = "https://github.com/kaset-player/kaset/releases/latest/download/latest.json"

// Embedded client release public keys (primary + future backup rotation).
var embeddedPublicKeyPEMs = []string{
	"-----BEGIN PUBLIC KEY-----\nMCowBQYDK2VwAyEAeTCNHNezcTLmzkOvfhAkZ3iuRIp/ZneWecGqiK3bRHw=\n-----END PUBLIC KEY-----\n",
}

// DefaultPublicKeys returns the embedded Ed25519 release verification keys.
func DefaultPublicKeys() []ed25519.PublicKey {
	keys := make([]ed25519.PublicKey, 0, len(embeddedPublicKeyPEMs))
	for _, raw := range embeddedPublicKeyPEMs {
		if pub, err := ParsePublicKeyPEM([]byte(raw)); err == nil {
			keys = append(keys, pub)
		}
	}
	return keys
}

// ParsePublicKeyPEM decodes a PKIX PEM-encoded Ed25519 public key.
func ParsePublicKeyPEM(data []byte) (ed25519.PublicKey, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("genel anahtar PEM çözümlenemedi")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("genel anahtar okunamadı: %w", err)
	}
	pub, ok := parsed.(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("genel anahtar Ed25519 değil")
	}
	return pub, nil
}

// Manifest is the signed release metadata published as latest.json.
type Manifest struct {
	Schema      int                 `json:"schema"`
	Channel     string              `json:"channel"`
	Version     string              `json:"version"`
	PublishedAt time.Time           `json:"published_at"`
	ExpiresAt   time.Time           `json:"expires_at"`
	Severity    string              `json:"severity"`
	Compat      Compat              `json:"compat"`
	Notes       []string            `json:"notes"`
	Artifacts   map[string]Artifact `json:"artifacts"`
}

// Compat describes peer version compatibility thresholds.
type Compat struct {
	RecommendedPeer string  `json:"recommended_peer,omitempty"`
	WarnBelowPeer   *string `json:"warn_below_peer"`
	BlockBelowPeer  *string `json:"block_below_peer"`
}

// Artifact describes one downloadable release binary or archive.
type Artifact struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

var (
	// ErrInvalidSignature indicates Ed25519 signature verification failed.
	ErrInvalidSignature = errors.New("yayın imzası doğrulanamadı")
	// ErrManifestExpired indicates the manifest is past its expiry time.
	ErrManifestExpired = errors.New("yayın manifestinin süresi dolmuş")
	// ErrDisallowedURL indicates an artifact or redirect URL is not on an allowed HTTPS host.
	ErrDisallowedURL = errors.New("izin verilmeyen indirme adresi")
)

// VerifySignature reports whether sig is a valid Ed25519 signature for data under any key in keys.
func VerifySignature(data, sig []byte, keys []ed25519.PublicKey) bool {
	if len(sig) != ed25519.SignatureSize {
		return false
	}
	for _, key := range keys {
		if len(key) == ed25519.PublicKeySize && ed25519.Verify(key, data, sig) {
			return true
		}
	}
	return false
}

// VerifyManifest verifies the Ed25519 signature, schema, expiry, and URL safety of a manifest.
func VerifyManifest(data, sig []byte, keys []ed25519.PublicKey, now time.Time, allowLocal bool) (Manifest, error) {
	if !VerifySignature(data, sig, keys) {
		return Manifest{}, ErrInvalidSignature
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("manifest JSON geçersiz: %w", err)
	}
	if m.Schema != 1 {
		return Manifest{}, fmt.Errorf("desteklenmeyen manifest şeması: %d", m.Schema)
	}
	if _, err := protocol.ParseVersion(m.Version); err != nil {
		return Manifest{}, fmt.Errorf("manifest sürümü geçersiz: %w", err)
	}
	switch m.Severity {
	case "info", "recommended", "critical":
	default:
		return Manifest{}, fmt.Errorf("geçersiz manifest önemi: %q", m.Severity)
	}
	if m.PublishedAt.IsZero() || m.ExpiresAt.IsZero() || !m.ExpiresAt.After(m.PublishedAt) {
		return Manifest{}, fmt.Errorf("manifest tarihleri geçersiz")
	}
	if m.PublishedAt.After(now.Add(24 * time.Hour)) {
		return Manifest{}, fmt.Errorf("manifest yayın tarihi gelecekte")
	}
	if !now.Before(m.ExpiresAt) {
		return Manifest{}, ErrManifestExpired
	}
	for platform, art := range m.Artifacts {
		if !AllowedDownloadURL(art.URL, allowLocal) {
			return Manifest{}, fmt.Errorf("%s: %w", platform, ErrDisallowedURL)
		}
		if len(art.SHA256) != 64 || art.Size <= 0 || art.Size > 128<<20 {
			return Manifest{}, fmt.Errorf("%s: geçersiz paket özeti veya boyutu", platform)
		}
	}
	return m, nil
}

// AllowedDownloadURL enforces HTTPS and official GitHub release hosts.
func AllowedDownloadURL(raw string, allowLocal bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if allowLocal && u.Scheme == "http" && (host == "127.0.0.1" || host == "localhost") {
		return true
	}
	if u.Scheme != "https" {
		return false
	}
	switch host {
	case "github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com", "raw.githubusercontent.com":
		return true
	default:
		return false
	}
}
