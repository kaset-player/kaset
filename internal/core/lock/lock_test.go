package lock

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

func TestLockHelperProcess(t *testing.T) {
	if os.Getenv("KASET_TEST_LOCK_HELPER") != "1" {
		return
	}
	lockPath := os.Getenv("KASET_TEST_LOCK_PATH")
	h, err := Acquire(lockPath, "kaset-gui")
	if err != nil {
		os.Exit(2)
	}
	// Signal readiness on stdout and hold until stdin closes.
	_, _ = os.Stdout.WriteString("LOCKED\n")
	buf := make([]byte, 1)
	_, _ = os.Stdin.Read(buf)
	_ = h.Close()
	os.Exit(0)
}

func TestExclusionBetweenTwoLockHoldersAndStaleTakeover(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })

	lockPath := filepath.Join(t.TempDir(), DefaultFilename)

	// 1. Start a real child process holding the lock as "kaset-gui".
	cmd := exec.Command(os.Args[0], "-test.run=^TestLockHelperProcess$")
	cmd.Env = append(os.Environ(),
		"KASET_TEST_LOCK_HELPER=1",
		"KASET_TEST_LOCK_PATH="+lockPath,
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
	childPID := cmd.Process.Pid
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	})

	ready := make([]byte, len("LOCKED\n"))
	if _, err := stdout.Read(ready); err != nil || string(ready) != "LOCKED\n" {
		t.Fatalf("child lock helper did not signal ready: %q err=%v", string(ready), err)
	}

	// 2. Second lock holder ("kaset") must be excluded with the exact message naming kaset-gui and childPID.
	_, err = Acquire(lockPath, "kaset")
	var already *AlreadyRunningError
	if !errors.As(err, &already) {
		t.Fatalf("expected *AlreadyRunningError, got %T (%v)", err, err)
	}
	if already.Holder.Frontend != "kaset-gui" || already.Holder.PID != childPID {
		t.Fatalf("unexpected holder info: %+v (want kaset-gui pid %d)", already.Holder, childPID)
	}
	wantMsg := "kaset is already running (kaset-gui, pid "
	if !strings.HasPrefix(already.Error(), wantMsg) || !strings.HasSuffix(already.Error(), "). Close it first.") {
		t.Fatalf("unexpected lock error message: %q", already.Error())
	}

	// 3. Kill child abruptly so its stale record remains in frontend.lock after PID death.
	_ = cmd.Process.Kill()
	_ = cmd.Wait()

	// Takeover must succeed and overwrite lock metadata with our PID and frontend.
	h, err := Acquire(lockPath, "kaset")
	if err != nil {
		t.Fatalf("expected stale lock takeover after child exit, got: %v", err)
	}
	defer func() { _ = h.Close() }()
	if !h.TookOverStale() {
		t.Fatal("expected TookOverStale() == true after taking over dead child lockfile")
	}
	if h.Info().Frontend != "kaset" || h.Info().PID != os.Getpid() || h.Info().StartedAt.IsZero() {
		t.Fatalf("unexpected new lock info: %+v", h.Info())
	}

	// 4. Also verify pre-existing stale JSON with a dead PID is taken over cleanly.
	_ = h.Close()
	staleBytes, _ := json.Marshal(Info{
		PID:       childPID,
		Frontend:  "kaset-gui",
		StartedAt: time.Now().Add(-time.Hour).UTC(),
	})
	if err := os.WriteFile(lockPath, staleBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	h2, err := Acquire(lockPath, "kaset")
	if err != nil {
		t.Fatalf("expected takeover of dead-PID file, got: %v", err)
	}
	defer func() { _ = h2.Close() }()
	if !h2.TookOverStale() || h2.Info().Frontend != "kaset" {
		t.Fatalf("expected stale takeover by kaset, got tookStale=%t info=%+v", h2.TookOverStale(), h2.Info())
	}
}
