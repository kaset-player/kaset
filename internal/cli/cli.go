// Package cli implements kaset's command-line interface.
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/version"
	"github.com/kaset-player/kaset/internal/tui"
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
		Short:         i18n.T("cli.root_short"),
		SilenceErrors: true,
		SilenceUsage:  true,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageError{i18n.T("cli.unknown_cmd", args[0])}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if runUpdate {
				return service.ApplyUpdate(cmd.Context(), cmd.OutOrStdout())
			}
			guard, err := service.AcquireFrontendLock()
			if err != nil {
				return err
			}
			defer func() { _ = guard.Close() }()
			if err := service.CheckDataDir(cmd.Context()); err != nil {
				return err
			}
			if missing := app.MissingPlaybackTools(); len(missing) != 0 {
				return i18n.Errorf("cli.missing_tools", strings.Join(missing, ", "))
			}
			return tui.Run(cmd.Context(), service)
		},
	}
	root.Flags().BoolVar(&runUpdate, "update", false, i18n.T("cli.flag_update"))
	root.SetArgs(os.Args[1:])
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return usageError{err.Error()}
	})
	root.AddCommand(newVersionCommand(), newUpdateCommand(service), newSearchCommand(service), newPlayCommand(service), newThumbnailCommand(service), newDoctorCommand(service), newPlaylistCommand(service), newLibraryCommand(service), newDownloadCommand(service), newCleanCommand(service), newLyricsCommand(service), newRoomCommand(service))
	if err := root.ExecuteContext(ctx); err != nil {
		var alreadyRunning *app.AlreadyRunningError
		if errors.As(err, &alreadyRunning) {
			_, _ = fmt.Fprintln(root.ErrOrStderr(), terminalText(alreadyRunning.Error(), true))
			return 1
		}
		_, _ = fmt.Fprintln(root.ErrOrStderr(), i18n.T("cli.error_prefix"), terminalText(err.Error(), true))
		var usage usageError
		if errors.As(err, &usage) {
			return 2
		}
		return 1
	}
	return 0
}
