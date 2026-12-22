package localmedia

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

type fakeRunner struct {
	calls int
	fn    func(ctx context.Context, name string, args ...string) ([]byte, error)
}

func (f *fakeRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	f.calls++
	return f.fn(ctx, name, args...)
}

const sampleFFprobeJSON = `{
  "streams": [
    {"codec_type": "audio", "codec_name": "flac"},
    {"codec_type": "video", "disposition": {"attached_pic": 1}}
  ],
  "format": {
    "duration": "215.420000",
    "tags": {
      "TITLE": "Test Track",
      "Artist": "Test Artist",
      "album": "Test Album"
    }
  }
}`

func TestAllowedExtensionAndLocalID(t *testing.T) {
	for _, ext := range []string{"a.mp3", "b.FLAC", "c.ogg", "d.opus", "e.m4a", "f.aac", "g.wav"} {
		if !IsAllowedExtension(ext) {
			t.Fatalf("expected %s to be allowed", ext)
		}
	}
	for _, ext := range []string{"a.m3u", "b.m3u8", "c.txt", "d.sh", "e.mp4", "f.exe"} {
		if IsAllowedExtension(ext) {
			t.Fatalf("expected %s to be rejected", ext)
		}
	}

	id := LocalID("/music/album/song.flac")
	if !IsLocalID(id) {
		t.Fatalf("LocalID %q failed IsLocalID", id)
	}
	if IsLocalID("dQw4w9WgXcQ") || IsLocalID("local-short") || IsLocalID("local-ZZZZZZZZZZZZZZZZ") {
		t.Fatal("invalid IDs must not pass IsLocalID")
	}
}

func TestProbeValidAndFallback(t *testing.T) {
	r := &fakeRunner{fn: func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name != "ffprobe" {
			t.Fatalf("unexpected binary %q", name)
		}
		return []byte(sampleFFprobeJSON), nil
	}}
	meta, err := Probe(context.Background(), r, "/tmp/song.flac")
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if meta.Title != "Test Track" || meta.Artist != "Test Artist" || meta.Album != "Test Album" {
		t.Fatalf("unexpected tags: %+v", meta)
	}
	if meta.DurationMS != 215420 || !meta.HasAudio || !meta.HasCover {
		t.Fatalf("unexpected stream fields: %+v", meta)
	}

	// Missing title falls back to filename without extension.
	r.fn = func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte(`{"streams":[{"codec_type":"audio"}],"format":{"duration":"12.5"}}`), nil
	}
	meta, err = Probe(context.Background(), r, "/tmp/My Song.mp3")
	if err != nil {
		t.Fatalf("Probe fallback: %v", err)
	}
	if meta.Title != "My Song" {
		t.Fatalf("got title %q, want My Song", meta.Title)
	}

	// No audio stream is rejected.
	r.fn = func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte(`{"streams":[{"codec_type":"video"}],"format":{"duration":"5"}}`), nil
	}
	if _, err := Probe(context.Background(), r, "/tmp/fake.mp3"); !errors.Is(err, ErrNoAudioStream) {
		t.Fatalf("expected ErrNoAudioStream, got %v", err)
	}
}

func TestScanFolderIncrementalAndSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()

	// Create valid audio file, cover image, non-audio file, and nested audio file.
	song1 := filepath.Join(root, "song1.flac")
	if err := os.WriteFile(song1, []byte("audio-1"), 0o600); err != nil {
		t.Fatal(err)
	}
	cover := filepath.Join(root, "cover.jpg")
	if err := os.WriteFile(cover, []byte("jpg"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("ignore"), 0o600); err != nil {
		t.Fatal(err)
	}
	nestedDir := filepath.Join(root, "sub")
	if err := os.MkdirAll(nestedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	song2 := filepath.Join(nestedDir, "song2.mp3")
	if err := os.WriteFile(song2, []byte("audio-2"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Create symlink pointing outside root (must be rejected).
	outsideSong := filepath.Join(outside, "secret.mp3")
	if err := os.WriteFile(outsideSong, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(outsideSong, filepath.Join(root, "escape.mp3")); err != nil {
			t.Fatal(err)
		}
	}

	r := &fakeRunner{fn: func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte(sampleFFprobeJSON), nil
	}}

	res, err := ScanFolder(context.Background(), r, root, nil, "")
	if err != nil {
		t.Fatalf("ScanFolder: %v", err)
	}
	if res.Added != 2 || res.Updated != 0 || res.Skipped != 0 || res.Failed != 0 {
		t.Fatalf("unexpected scan counts: %+v", res)
	}
	if len(res.Tracks) != 2 {
		t.Fatalf("got %d tracks, want 2", len(res.Tracks))
	}
	for _, tr := range res.Tracks {
		if filepath.Base(tr.Path) == "escape.mp3" {
			t.Fatal("symlink escaping root must not be scanned")
		}
		if filepath.Base(tr.Path) == "song1.flac" && tr.ThumbPath == "" {
			t.Fatal("expected folder cover.jpg to be attached to song1.flac")
		}
	}

	// Incremental rescan: unchanged files must be skipped without invoking ffprobe.
	existing := make(map[string]ExistingFile, len(res.Tracks))
	for _, tr := range res.Tracks {
		existing[tr.Path] = ExistingFile{ID: tr.ID, Size: tr.Size, ModTime: tr.ModTime}
	}
	r.calls = 0
	res2, err := ScanFolder(context.Background(), r, root, existing, "")
	if err != nil {
		t.Fatalf("ScanFolder incremental: %v", err)
	}
	if res2.Skipped != 2 || res2.Added != 0 || res2.Updated != 0 || r.calls != 0 {
		t.Fatalf("expected 2 skipped and 0 ffprobe calls, got %+v calls=%d", res2, r.calls)
	}

	// Touch song1 mtime -> should re-probe only song1 as Updated.
	future := time.Now().Add(5 * time.Second)
	if err := os.Chtimes(song1, future, future); err != nil {
		t.Fatal(err)
	}
	res3, err := ScanFolder(context.Background(), r, root, existing, "")
	if err != nil {
		t.Fatalf("ScanFolder updated: %v", err)
	}
	if res3.Updated != 1 || res3.Skipped != 1 || r.calls != 1 {
		t.Fatalf("expected 1 updated, 1 skipped, 1 call; got %+v calls=%d", res3, r.calls)
	}
}

func TestComputeSHA256AndMatchDescriptor(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.mp3")
	if err := os.WriteFile(p, []byte("kaset-audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	sum, err := ComputeSHA256(context.Background(), p)
	if err != nil || len(sum) != 64 {
		t.Fatalf("ComputeSHA256: sum=%q err=%v", sum, err)
	}

	candidates := []Candidate{
		{ID: "local-1111111111111111", Title: "Bir Şarkı!", Artist: "Sanatçı", Album: "Albüm", DurationMS: 200000, Size: 5_000_000, SHA256: sum},
	}
	// Exact hash match
	m := MatchDescriptor(Descriptor{Title: "Other", SHA256: sum}, candidates)
	if m.Kind != MatchExact || m.Candidate.ID != candidates[0].ID {
		t.Fatalf("expected exact match, got %+v", m)
	}
	// Probable match without hash
	m = MatchDescriptor(Descriptor{Title: "bir şarkı", Artist: "sanatçı", DurationMS: 200500, Size: 5_100_000}, candidates)
	if m.Kind != MatchProbable {
		t.Fatalf("expected probable match, got %+v", m)
	}
	// Duration outside ±1s -> no match
	m = MatchDescriptor(Descriptor{Title: "bir şarkı", Artist: "sanatçı", DurationMS: 205000, Size: 5_000_000}, candidates)
	if m.Kind != MatchNone {
		t.Fatalf("expected no match for >1s duration diff, got %+v", m)
	}
}
