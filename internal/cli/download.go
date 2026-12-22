package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
)

func newDownloadCommand(service *app.Service) *cobra.Command {
	var format string
	var asJSON bool
	cmd := &cobra.Command{
		Use: i18n.T("cli.download_use"), Short: i18n.T("cli.download_short"),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageError{i18n.T("cli.download_usage")}
			}
			switch format {
			case "", "opus", "m4a", "mp3":
				return nil
			default:
				return usageError{i18n.T("cli.download_format_err")}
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
	cmd.Flags().StringVar(&format, "format", "", i18n.T("cli.download_flag_format"))
	cmd.Flags().BoolVar(&asJSON, "json", false, i18n.T("cli.download_flag_json"))
	return cmd
}
