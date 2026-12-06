package download

import (
	"bytes"
	"context"
	"io"
	"strings"
)

const progressPrefix = "__KASET_PROGRESS__:"

// ProgressRunner separates yt-dlp progress lines from its final JSON result.
type ProgressRunner struct {
	Progress func(string)
	RunTo    func(context.Context, io.Writer, ...string) error
}

// Run invokes yt-dlp and emits progress as complete lines arrive.
func (r ProgressRunner) Run(ctx context.Context, args ...string) ([]byte, error) {
	args = append([]string{
		"--progress", "--newline", "--progress-delta", "0.25",
		"--progress-template", "download:" + progressPrefix + "%(progress._percent_str)s",
	}, args...)
	output := &progressOutput{report: r.Progress}
	if err := r.RunTo(ctx, output, args...); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(append(output.result.Bytes(), output.line...)), nil
}

type progressOutput struct {
	report func(string)
	line   []byte
	result bytes.Buffer
}

func (w *progressOutput) Write(p []byte) (int, error) {
	w.line = append(w.line, p...)
	for {
		line, rest, found := bytes.Cut(w.line, []byte{'\n'})
		if !found {
			break
		}
		if progress, ok := strings.CutPrefix(string(line), progressPrefix); ok {
			w.report(strings.TrimSpace(progress))
		} else {
			w.result.Write(line)
			w.result.WriteByte('\n')
		}
		w.line = rest
	}
	return len(p), nil
}
