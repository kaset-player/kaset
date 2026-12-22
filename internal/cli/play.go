package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
)

func newPlayCommand(service *app.Service) *cobra.Command {
	var shuffle bool
	cmd := &cobra.Command{
		Use:   i18n.T("cli.play_use"),
		Short: i18n.T("cli.play_short"),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				return usageError{i18n.T("cli.play_usage")}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			guard, err := service.AcquireFrontendLock()
			if err != nil {
				return err
			}
			defer func() { _ = guard.Close() }()
			return service.Play(cmd.Context(), args[0], shuffle)
		},
	}
	cmd.Flags().BoolVar(&shuffle, "shuffle", false, i18n.T("cli.play_flag_shuffle"))
	return cmd
}
