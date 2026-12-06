package cli

import (
	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/app"
	"github.com/kaset-player/kaset/internal/tui"
)

func newThumbnailCommand(service *app.Service) *cobra.Command {
	var mode string
	cmd := &cobra.Command{
		Use:   "thumbnail <video-kimliği|url>",
		Short: "YouTube küçük resmini terminalde önizle",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageError{"kullanım: kaset thumbnail <video-kimliği|url>"}
			}
			switch mode {
			case "auto", "kitty", "sixel", "symbols":
				return nil
			default:
				return usageError{"--protocol: auto, kitty, sixel veya symbols olmalı"}
			}
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return tui.PreviewThumbnail(cmd.Context(), service, args[0], mode)
		},
	}
	cmd.Flags().StringVar(&mode, "protocol", "auto", "Terminal çizim protokolü")
	return cmd
}
