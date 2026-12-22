package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/lock"
)

func TestCLILockHelperProcess(t *testing.T) {
	if os.Getenv("KASET_CLI_TEST_LOCK_HELPER") != "1" {
		return
	}
	h, err := lock.Acquire(os.Getenv("KASET_CLI_TEST_LOCK_PATH"), app.FrontendGUI)
	if err != nil {
		os.Exit(2)
	}
	_, _ = os.Stdout.WriteString("LOCKED\n")
	buf := make([]byte, 1)
	_, _ = os.Stdin.Read(buf)
	_ = h.Close()
	os.Exit(0)
}

func TestCLIFrontendLockExclusionAndNonPlaybackExemption(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })

	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(paths.DataDir(), lock.DefaultFilename)

	cmd := exec.Command(os.Args[0], "-test.run=^TestCLILockHelperProcess$")
	cmd.Env = append(os.Environ(),
		"KASET_CLI_TEST_LOCK_HELPER=1",
		"KASET_CLI_TEST_LOCK_PATH="+lockPath,
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	})
	ready := make([]byte, len("LOCKED\n"))
	if _, err := stdout.Read(ready); err != nil || string(ready) != "LOCKED\n" {
		t.Fatalf("helper failed: %v", err)
	}

	origArgs := os.Args
	t.Cleanup(func() { os.Args = origArgs })

	// 1. Non-playback subcommand `kaset version` succeeds while lock is held.
	os.Args = []string{"kaset", "version"}
	svc := app.New(nil)
	if code := Execute(context.Background(), svc); code != 0 {
		t.Fatalf("expected `kaset version` to succeed while locked, got exit code %d", code)
	}

	// 2. Interactive TUI launch (`kaset` with no subcommand) refuses cleanly with exit code 1.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	origStderr := os.Stderr
	os.Stderr = w
	os.Args = []string{"kaset"}
	code := Execute(context.Background(), svc)
	_ = w.Close()
	os.Stderr = origStderr
	var out [512]byte
	n, _ := r.Read(out[:])
	_ = r.Close()
	gotErr := strings.TrimSpace(string(out[:n]))
	if code != 1 {
		t.Fatalf("expected exit code 1 when locked, got %d", code)
	}
	if !strings.HasPrefix(gotErr, "kaset is already running (kaset-gui, pid ") || !strings.HasSuffix(gotErr, "). Close it first.") {
		t.Fatalf("unexpected stderr output: %q", gotErr)
	}
}
