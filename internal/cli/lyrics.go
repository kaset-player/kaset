package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/app"
)

func newLyricsCommand(service *app.Service) *cobra.Command {
	return &cobra.Command{
		Use: "lyrics <dosya|video-kimliği|url>", Short: "Yerel LRC veya TXT şarkı sözünü göster",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageError{"kullanım: kaset lyrics <dosya|video-kimliği|url>"}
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
