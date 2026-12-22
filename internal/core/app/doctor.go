package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/update"
	"github.com/kaset-player/kaset/internal/core/version"
)

// DependencyCheck describes a single system tool probe.
type DependencyCheck struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	Version  string `json:"version,omitempty"`
	Detail   string `json:"detail,omitempty"`
	Optional bool   `json:"optional"`
}

// DoctorReport contains configuration paths and system tool diagnostics.
type DoctorReport struct {
	Version     string            `json:"version"`
	InstallKind string            `json:"install_kind"`
	UpdateHint  string            `json:"update_hint"`
	Paths       config.Paths      `json:"paths"`
	ConfigError string            `json:"config_error,omitempty"`
	Tools       []DependencyCheck `json:"tools"`
}

// Doctor inspects locally available tools without installing them.
func (s *Service) Doctor(ctx context.Context) (DoctorReport, error) {
	paths, err := config.ResolvePaths()
	if err != nil {
		return DoctorReport{}, err
	}
	exe, _ := os.Executable()
	kind := update.DetectFrontendInstallKind(exe, s.Frontend(), version.Number)
	report := DoctorReport{
		Version:     version.Number,
		InstallKind: string(kind),
		UpdateHint:  update.InstallHint(kind),
		Paths:       paths,
	}
	if _, err := config.Load(paths.Config); err != nil {
		report.ConfigError = err.Error()
	}

	probes := []struct {
		name, program string
		args          []string
		optional      bool
	}{
		{"yt-dlp", "yt-dlp", []string{"--version"}, false},
		{"mpv", "mpv", []string{"--version"}, false},
		{"ffmpeg", "ffmpeg", []string{"-version"}, false},
		{"ffprobe", "ffprobe", []string{"-version"}, false},
		{"chafa", "chafa", []string{"--version"}, true},
		{"mutagen", "python3", []string{"-c", "import importlib.util, sys; sys.exit(3) if importlib.util.find_spec('mutagen') is None else None; from mutagen import version_string; print(version_string)"}, true},
	}
	for _, probe := range probes {
		if err := ctx.Err(); err != nil {
			return DoctorReport{}, err
		}
		check := checkTool(ctx, probe.name, probe.program, probe.args...)
		check.Optional = probe.optional
		if check.Name == "mutagen" && check.Status == "missing" && check.Detail == "" {
			check.Detail = i18n.T("app.doctor_mutagen_detail")
		}
		if check.Name == "yt-dlp" && check.Status == "ok" {
			ver, _, _ := strings.Cut(check.Version, "-")
			if date, err := time.Parse("2006.01.02", ver); err == nil && time.Since(date) > 30*24*time.Hour {
				check.Detail = i18n.T("app.doctor_ytdlp_old")
			}
		}
		report.Tools = append(report.Tools, check)
	}
	if err := ctx.Err(); err != nil {
		return DoctorReport{}, err
	}
	return report, nil
}

func checkTool(ctx context.Context, name, program string, args ...string) DependencyCheck {
	check := DependencyCheck{Name: name, Status: "ok"}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, program, args...).Output()
	switch {
	case err == nil:
		check.Version, _, _ = strings.Cut(strings.TrimSpace(string(output)), "\n")
	case ctx.Err() != nil:
		check.Status = "error"
		check.Detail = ctx.Err().Error()
	case errors.Is(err, exec.ErrNotFound):
		check.Status = "missing"
		if name != program {
			check.Detail = i18n.T("app.doctor_missing_program", program)
		}
	default:
		var exit *exec.ExitError
		if name == "mutagen" && errors.As(err, &exit) && exit.ExitCode() == 3 {
			check.Status = "missing"
		} else {
			check.Status = "error"
			check.Detail = err.Error()
		}
	}
	return check
}

// MissingPlaybackTools reports unavailable executables without starting subprocesses.
func MissingPlaybackTools() []string {
	var missing []string
	for _, name := range []string{"mpv", "yt-dlp", "ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(name); err != nil {
			missing = append(missing, name)
		}
	}
	return missing
}

// CheckPlaybackTools verifies that required external media tools (mpv, yt-dlp, ffmpeg, ffprobe)
// are discoverable on PATH. Both frontends share this startup check.
func CheckPlaybackTools() error {
	if missing := MissingPlaybackTools(); len(missing) != 0 {
		return i18n.Errorf("cli.missing_tools", strings.Join(missing, ", "))
	}
	return nil
}
