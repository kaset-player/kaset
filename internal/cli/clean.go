package cli

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
)

func newCleanCommand(service *app.Service) *cobra.Command {
	var confirm, asJSON bool
	cmd := &cobra.Command{
		Use: "clean", Short: i18n.T("cli.clean_short"),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageError{i18n.T("cli.clean_usage")}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			items, err := service.Clean(cmd.Context(), confirm)
			if items == nil {
				return err
			}
			if asJSON {
				return errors.Join(err, json.NewEncoder(cmd.OutOrStdout()).Encode(items))
			}
			for _, item := range items {
				if _, writeErr := fmt.Fprintln(cmd.OutOrStdout(), terminalText(item.Path, false)); writeErr != nil {
					return errors.Join(err, writeErr)
				}
			}
			if !confirm && len(items) != 0 {
				_, writeErr := fmt.Fprintln(cmd.ErrOrStderr(), i18n.T("cli.clean_confirm_hint"))
				return errors.Join(err, writeErr)
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&confirm, "yes", false, i18n.T("cli.clean_flag_yes"))
	cmd.Flags().BoolVar(&asJSON, "json", false, i18n.T("cli.clean_flag_json"))
	return cmd
}
