package cli

import (
	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/tui"
)

func newThumbnailCommand(service *app.Service) *cobra.Command {
	var mode string
	cmd := &cobra.Command{
		Use:   i18n.T("cli.thumb_use"),
		Short: i18n.T("cli.thumb_short"),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageError{i18n.T("cli.thumb_usage")}
			}
			switch mode {
			case "auto", "kitty", "sixel", "symbols":
				return nil
			default:
				return usageError{i18n.T("cli.thumb_proto_err")}
			}
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return tui.PreviewThumbnail(cmd.Context(), service, args[0], mode)
		},
	}
	cmd.Flags().StringVar(&mode, "protocol", "auto", i18n.T("cli.thumb_flag_proto"))
	return cmd
}
