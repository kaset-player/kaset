package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
)

func newLyricsCommand(service *app.Service) *cobra.Command {
	return &cobra.Command{
		Use: i18n.T("cli.lyrics_use"), Short: i18n.T("cli.lyrics_short"),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageError{i18n.T("cli.lyrics_usage")}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			text, err := service.Lyrics(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			_, err = io.WriteString(cmd.OutOrStdout(), terminalText(text, true))
			return err
		},
	}
}
