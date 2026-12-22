package youtube

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// ExecRunner starts the system yt-dlp executable.
type ExecRunner struct{}

// Run captures yt-dlp's standard output and reports process failures.
func (r ExecRunner) Run(ctx context.Context, args ...string) ([]byte, error) {
	var output bytes.Buffer
	if err := r.RunTo(ctx, &output, args...); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

// RunTo streams yt-dlp output to the supplied writer.
func (ExecRunner) RunTo(ctx context.Context, output io.Writer, args ...string) error {
	end := slices.Index(args, "--")
	authenticated := end >= 0 && slices.Contains(args[:end], "--cookies-from-browser")
	cmd := exec.CommandContext(ctx, "yt-dlp", args...)
	cmd.Stdout = output
	var stderr bytes.Buffer
	if authenticated {
		dir, err := browserTempDir()
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		cmd.Env = append(cmd.Environ(), "TMPDIR="+dir, "TMP="+dir, "TEMP="+dir)
	} else {
		cmd.Stderr = &stderr
	}
	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		if authenticated {
			return i18n.Errorf("youtube.browser_session_failed", err)
		}
		lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
		return fmt.Errorf("yt-dlp: %w: %s", err, strings.Join(lines[max(0, len(lines)-3):], "\n"))
	}
	return nil
}
