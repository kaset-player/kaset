package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/app"
)

func newDownloadCommand(service *app.Service) *cobra.Command {
	var format string
	var asJSON bool
	cmd := &cobra.Command{
		Use: "download <video-kimliği|url>", Short: "YouTube sesini kapak ve metadata ile indir",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageError{"kullanım: kaset download <video-kimliği|url>"}
			}
			switch format {
			case "", "opus", "m4a", "mp3":
				return nil
			default:
				return usageError{"--format opus, m4a veya mp3 olmalı"}
			}
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := service.Download(cmd.Context(), args[0], format)
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]string{"path": path})
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), terminalText(path, false))
			return err
		},
	}
	cmd.Flags().StringVar(&format, "format", "", "Ses biçimi (opus, m4a, mp3)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "İndirilen dosya yolunu JSON olarak yaz")
	return cmd
}
