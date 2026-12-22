package update

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"io"
	"net/http"
	"time"

	protocol "github.com/kaset-player/kaset-protocol"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// Checker fetches and verifies signed release manifests with ETag caching.
type Checker struct {
	ManifestURL    string
	Keys           []ed25519.PublicKey
	StatePath      string
	HTTPClient     *http.Client
	Now            func() time.Time
	Interval       time.Duration
	AllowLocalHTTP bool
}

// CheckResult describes the outcome of an update check.
type CheckResult struct {
	CurrentVersion string
	Available      bool
	Manifest       *Manifest
	Skipped        bool
	FromCache      bool
}

// Check queries the release manifest when due (or when force is true) and updates local state.
func (c *Checker) Check(ctx context.Context, currentVersion string, force bool) (CheckResult, error) {
	now := time.Now()
	if c.Now != nil {
		now = c.Now()
	}
	interval := c.Interval
	if interval <= 0 {
		interval = DefaultCheckInterval
	}
	st, _ := LoadState(c.StatePath)
	if !force && !ShouldCheck(st, now, interval) {
		return buildCheckResult(st, currentVersion, now, true), nil
	}
	manifestURL := c.ManifestURL
	if manifestURL == "" {
		manifestURL = DefaultManifestURL
	}
	if !AllowedDownloadURL(manifestURL, c.AllowLocalHTTP) {
		return CheckResult{}, ErrDisallowedURL
	}
	keys := c.Keys
	if len(keys) == 0 {
		keys = DefaultPublicKeys()
	}
	client := c.httpClient(force)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return CheckResult{}, err
	}
	if st.ETag != "" && !force {
		req.Header.Set("If-None-Match", st.ETag)
	}
	res, err := client.Do(req)
	if err != nil {
		return CheckResult{}, i18n.Errorf("update.check_failed", err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode == http.StatusNotModified {
		st.CheckedAt = now.UTC()
		if c.StatePath != "" {
			_ = SaveState(c.StatePath, st)
		}
		return buildCheckResult(st, currentVersion, now, true), nil
	}
	if res.StatusCode != http.StatusOK {
		return CheckResult{}, i18n.Errorf("update.server_http", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 256<<10))
	if err != nil {
		return CheckResult{}, i18n.Errorf("update.manifest_read", err)
	}
	sigData, err := fetchBytes(ctx, client, manifestURL+".sig", 4096)
	if err != nil {
		return CheckResult{}, i18n.Errorf("update.manifest_sig", err)
	}
	manifest, err := VerifyManifest(data, sigData, keys, now, c.AllowLocalHTTP)
	if err != nil {
		return CheckResult{}, err
	}
	// Prevent downgrade relative to an unexpired previously verified manifest.
	if st.Manifest != nil && now.Before(st.Manifest.ExpiresAt) {
		if cmp, err := protocol.CompareVersion(manifest.Version, st.Manifest.Version); err == nil && cmp < 0 {
			return CheckResult{}, i18n.Errorf("update.downgrade_rejected", manifest.Version, st.Manifest.Version)
		}
	}
	st.CheckedAt = now.UTC()
	st.ETag = res.Header.Get("ETag")
	st.Manifest = &manifest
	if c.StatePath != "" {
		_ = SaveState(c.StatePath, st)
	}
	return buildCheckResult(st, currentVersion, now, false), nil
}

// Skip records a version to suppress non-critical update banners.
func (c *Checker) Skip(ver string) error {
	if _, err := protocol.ParseVersion(ver); err != nil {
		return err
	}
	st, _ := LoadState(c.StatePath)
	st.SkippedVersion = ver
	return SaveState(c.StatePath, st)
}

func (c *Checker) httpClient(force bool) *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	timeout := 3 * time.Second
	if force {
		timeout = 15 * time.Second
	}
	allowLocal := c.AllowLocalHTTP
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return i18n.Err("update.too_many_redirects")
			}
			if !AllowedDownloadURL(req.URL.String(), allowLocal) {
				return ErrDisallowedURL
			}
			return nil
		},
	}
}

func fetchBytes(ctx context.Context, client *http.Client, rawURL string, maxSize int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, maxSize))
}

func buildCheckResult(st CheckState, currentVersion string, now time.Time, fromCache bool) CheckResult {
	res := CheckResult{CurrentVersion: currentVersion, FromCache: fromCache}
	if st.Manifest == nil || !now.Before(st.Manifest.ExpiresAt) {
		return res
	}
	m := *st.Manifest
	res.Manifest = &m
	cmp, err := protocol.CompareVersion(m.Version, currentVersion)
	if err != nil || cmp <= 0 {
		return res
	}
	res.Available = true
	if m.Severity != "critical" && st.SkippedVersion == m.Version {
		res.Skipped = true
	}
	return res
}
