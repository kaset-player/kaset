package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaultPublicKeysParse(t *testing.T) {
	keys := DefaultPublicKeys()
	if len(keys) == 0 {
		t.Fatal("expected embedded default public key")
	}
}

func TestCheckerVerifyETagExpirySkipAndDowngrade(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)

	makeManifest := func(ver, severity string, expires time.Time) ([]byte, []byte) {
		m := Manifest{
			Schema:      1,
			Channel:     "preview",
			Version:     ver,
			PublishedAt: now.Add(-time.Hour),
			ExpiresAt:   expires,
			Severity:    severity,
			Artifacts: map[string]Artifact{
				"linux-amd64": {
					URL:    "https://github.com/kaset-player/kaset/releases/download/v" + ver + "/kaset-" + ver + "-linux-amd64.tar.gz",
					SHA256: "0000000000000000000000000000000000000000000000000000000000000000",
					Size:   1024,
				},
			},
		}
		data, _ := json.Marshal(m)
		sig := ed25519.Sign(priv, data)
		return data, sig
	}

	var curData, curSig []byte
	curETag := `"v023"`
	fetches := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest.json":
			fetches++
			if r.Header.Get("If-None-Match") == curETag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", curETag)
			_, _ = w.Write(curData)
		case "/latest.json.sig":
			_, _ = w.Write(curSig)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	statePath := filepath.Join(t.TempDir(), "update_state.json")
	curNow := now
	checker := &Checker{
		ManifestURL:    srv.URL + "/latest.json",
		Keys:           []ed25519.PublicKey{pub},
		StatePath:      statePath,
		Now:            func() time.Time { return curNow },
		AllowLocalHTTP: true,
	}

	// 1. Valid manifest 0.2.3 -> available.
	curData, curSig = makeManifest("0.2.3", "recommended", now.Add(30*24*time.Hour))
	res, err := checker.Check(context.Background(), "0.2.2", false)
	if err != nil || !res.Available || res.Manifest == nil || res.Manifest.Version != "0.2.3" {
		t.Fatalf("unexpected check result: %+v err=%v", res, err)
	}

	// 2. Within 12h interval -> served from cache without network call.
	prevFetches := fetches
	res, err = checker.Check(context.Background(), "0.2.2", false)
	if err != nil || !res.FromCache || fetches != prevFetches {
		t.Fatalf("expected cached check within 12h: fromCache=%t fetches=%d/%d err=%v", res.FromCache, fetches, prevFetches, err)
	}

	// 3. Skip suppresses recommended version.
	if err := checker.Skip("0.2.3"); err != nil {
		t.Fatal(err)
	}
	res, err = checker.Check(context.Background(), "0.2.2", false)
	if err != nil || !res.Skipped {
		t.Fatalf("expected skipped=true for 0.2.3, got %+v err=%v", res, err)
	}

	// 4. After 12h with ETag 304 -> still valid from cache.
	curNow = now.Add(13 * time.Hour)
	res, err = checker.Check(context.Background(), "0.2.2", false)
	if err != nil || !res.FromCache || fetches != prevFetches+1 {
		t.Fatalf("expected 304 ETag hit: %+v err=%v", res, err)
	}

	// 5. Critical manifest cannot be skipped.
	curETag = `"v023-crit"`
	curData, curSig = makeManifest("0.2.3", "critical", curNow.Add(30*24*time.Hour))
	res, err = checker.Check(context.Background(), "0.2.2", true)
	if err != nil || !res.Available || res.Skipped {
		t.Fatalf("critical release must not be skipped: %+v err=%v", res, err)
	}

	// 6. Downgrade manifest (0.2.2 < cached 0.2.3) is rejected.
	curETag = `"v022-down"`
	curData, curSig = makeManifest("0.2.2", "info", curNow.Add(30*24*time.Hour))
	if _, err := checker.Check(context.Background(), "0.2.1", true); err == nil {
		t.Fatal("expected downgrade rejection")
	}

	// 7. Bad signature is rejected.
	curETag = `"bad-sig"`
	curData, curSig = makeManifest("0.2.4", "info", curNow.Add(30*24*time.Hour))
	curSig[0] ^= 0xff
	if _, err := checker.Check(context.Background(), "0.2.2", true); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature, got %v", err)
	}

	// 8. Expired manifest is rejected.
	curETag = `"expired"`
	curData, curSig = makeManifest("0.2.4", "info", curNow.Add(-time.Minute))
	if _, err := checker.Check(context.Background(), "0.2.2", true); !errors.Is(err, ErrManifestExpired) {
		t.Fatalf("expected ErrManifestExpired, got %v", err)
	}
}

func TestDownloadAndVerifyArtifact(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("fake release archive payload")
	sum := sha256.Sum256(payload)
	sig := ed25519.Sign(priv, payload)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/kaset.tar.gz":
			_, _ = w.Write(payload)
		case "/kaset.tar.gz.sig":
			_, _ = w.Write(sig)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	art := Artifact{
		URL:    srv.URL + "/kaset.tar.gz",
		SHA256: hex.EncodeToString(sum[:]),
		Size:   int64(len(payload)),
	}
	outPath, err := DownloadAndVerify(context.Background(), art, []ed25519.PublicKey{pub}, nil, true, t.TempDir())
	if err != nil || filepath.Base(outPath) != "kaset.tar.gz" {
		t.Fatalf("DownloadAndVerify valid failed: path=%q err=%v", outPath, err)
	}

	// Tampered SHA fails.
	badArt := art
	badArt.SHA256 = "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	if _, err := DownloadAndVerify(context.Background(), badArt, []ed25519.PublicKey{pub}, nil, true, t.TempDir()); err == nil {
		t.Fatal("expected SHA mismatch error")
	}

	// Disallowed host fails when allowLocal is false.
	if AllowedDownloadURL("https://evil.example.com/kaset.tar.gz", false) {
		t.Fatal("AllowedDownloadURL accepted untrusted host")
	}
}
