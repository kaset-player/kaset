// Package cli implements kaset's command-line interface.
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/app"
	"github.com/kaset-player/kaset/internal/tui"
	"github.com/kaset-player/kaset/internal/version"
)

type usageError struct{ message string }

func (e usageError) Error() string { return e.message }

// Execute runs the command line and returns the process exit code.
func Execute(ctx context.Context, service *app.Service) int {
	// Allow launching the interactive TUI directly from Windows Explorer / Start Menu shortcuts.
	cobra.MousetrapHelpText = ""
	app.CleanupOldBinary()
	var runUpdate bool
	root := &cobra.Command{
		Use:           "kaset",
		Version:       version.Number,
		Short:         "Terminal için YouTube müzik aracı",
		SilenceErrors: true,
		SilenceUsage:  true,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageError{fmt.Sprintf("bilinmeyen komut: %q", args[0])}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if runUpdate {
				return service.ApplyUpdate(cmd.Context(), cmd.OutOrStdout())
			}
			if missing := app.MissingPlaybackTools(); len(missing) != 0 {
				return fmt.Errorf("eksik araçlar: %s. Kurduktan sonra kaset doctor ile doğrula", strings.Join(missing, ", "))
			}
			return tui.Run(cmd.Context(), service)
		},
	}
	root.Flags().BoolVar(&runUpdate, "update", false, "Yeni Kaset sürümünü indir ve uygula")
	root.SetArgs(os.Args[1:])
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return usageError{err.Error()}
	})
	root.AddCommand(newVersionCommand(), newUpdateCommand(service), newSearchCommand(service), newPlayCommand(service), newThumbnailCommand(service), newDoctorCommand(service), newPlaylistCommand(service), newLibraryCommand(service), newDownloadCommand(service), newCleanCommand(service), newLyricsCommand(service), newRoomCommand(service))
	if err := root.ExecuteContext(ctx); err != nil {
		_, _ = fmt.Fprintln(root.ErrOrStderr(), "Hata:", terminalText(err.Error(), true))
		var usage usageError
		if errors.As(err, &usage) {
			return 2
		}
		return 1
	}
	return 0
}
