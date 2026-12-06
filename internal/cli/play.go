package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/app"
)

func newPlayCommand(service *app.Service) *cobra.Command {
	var shuffle bool
	cmd := &cobra.Command{
		Use:   "play <dosya|video-kimliği|url|playlist>",
		Short: "Dosya, YouTube videosu veya playlist çal",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				return usageError{"kullanım: kaset play <dosya|video-kimliği|url|playlist>"}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return service.Play(cmd.Context(), args[0], shuffle)
		},
	}
	cmd.Flags().BoolVar(&shuffle, "shuffle", false, "Playlist sırasını karıştır")
	return cmd
}
