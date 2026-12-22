package update

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	protocol "github.com/kaset-player/kaset-protocol"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// Checker fetches and verifies signed release manifests with ETag and shared 12-hour state caching.
type Checker struct {
	Frontend       string
	GOOS           string
	GOARCH         string
	ManifestURL    string
	Keys           []ed25519.PublicKey
	StatePath      string
	HTTPClient     *http.Client
	Now            func() time.Time
	Interval       time.Duration
	AllowLocalHTTP bool
}

// CheckResult describes the outcome of an update check for a specific frontend.
type CheckResult struct {
	Frontend       string
	CurrentVersion string
	Available      bool
	Manifest       *Manifest
	ArtifactKey    string
	Artifact       *Artifact
	Skipped        bool
	FromCache      bool
}

func (c *Checker) frontendName() string {
	f := strings.TrimSpace(c.Frontend)
	if f == "" {
		return "kaset"
	}
	return f
}

func (c *Checker) nowAndInterval() (time.Time, time.Duration) {
	now := time.Now()
	if c.Now != nil {
		now = c.Now()
	}
	interval := c.Interval
	if interval <= 0 {
		interval = DefaultCheckInterval
	}
	return now, interval
}

// Check queries the release manifest when due (or when force is true) and updates shared local state.
func (c *Checker) Check(ctx context.Context, currentVersion string, force bool) (CheckResult, error) {
	now, interval := c.nowAndInterval()
	frontend := c.frontendName()
	st, _ := LoadState(c.StatePath)
	if !force && !ShouldCheck(st, now, interval) {
		return buildCheckResult(st, currentVersion, frontend, c.GOOS, c.GOARCH, now, true), nil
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
		return buildCheckResult(st, currentVersion, frontend, c.GOOS, c.GOARCH, now, true), nil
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
	return buildCheckResult(st, currentVersion, frontend, c.GOOS, c.GOARCH, now, false), nil
}

// CheckNotice performs a throttled background update check for this frontend and suppresses
// duplicate non-critical notifications across frontends sharing StatePath within the check interval.
func (c *Checker) CheckNotice(ctx context.Context, currentVersion string) (CheckResult, bool, error) {
	now, interval := c.nowAndInterval()
	res, err := c.Check(ctx, currentVersion, false)
	if err != nil || !res.Available || res.Skipped || res.Manifest == nil {
		return res, false, err
	}
	st, _ := LoadState(c.StatePath)
	if res.Manifest.Severity != "critical" && !st.NotifiedAt.IsZero() && now.Sub(st.NotifiedAt) < interval {
		return res, false, nil
	}
	st.NotifiedAt = now.UTC()
	if c.StatePath != "" {
		_ = SaveState(c.StatePath, st)
	}
	return res, true, nil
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

func buildCheckResult(st CheckState, currentVersion, frontend, goos, goarch string, now time.Time, fromCache bool) CheckResult {
	res := CheckResult{
		Frontend:       frontend,
		CurrentVersion: currentVersion,
		FromCache:      fromCache,
	}
	if st.Manifest == nil || !now.Before(st.Manifest.ExpiresAt) {
		return res
	}
	m := *st.Manifest
	res.Manifest = &m
	cmp, err := protocol.CompareVersion(m.Version, currentVersion)
	if err != nil || cmp <= 0 {
		return res
	}
	art, key, ok := ResolveArtifactFor(m, frontend, goos, goarch)
	if !ok {
		return res
	}
	res.Available = true
	res.ArtifactKey = key
	res.Artifact = &art
	if m.Severity != "critical" && st.SkippedVersion == m.Version {
		res.Skipped = true
	}
	return res
}
