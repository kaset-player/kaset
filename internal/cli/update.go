package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
)

func newUpdateCommand(service *app.Service) *cobra.Command {
	var checkOnly bool
	var skipVersion string
	cmd := &cobra.Command{
		Use:   "update",
		Short: i18n.T("cli.update_short"),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageError{i18n.T("cli.update_usage")}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if skipVersion != "" {
				if err := service.SkipUpdate(skipVersion); err != nil {
					return err
				}
				_, err := fmt.Fprint(cmd.OutOrStdout(), i18n.T("cli.update_skipped", skipVersion))
				return err
			}
			if checkOnly {
				res, err := service.CheckUpdate(cmd.Context(), true)
				if err != nil {
					return err
				}
				if !res.Available || res.Manifest == nil {
					_, err := fmt.Fprint(cmd.OutOrStdout(), i18n.T("cli.update_up_to_date", res.CurrentVersion))
					return err
				}
				_, err = fmt.Fprint(cmd.OutOrStdout(), i18n.T("cli.update_available", res.Manifest.Version, res.Manifest.Severity))
				return err
			}
			return service.ApplyUpdate(cmd.Context(), cmd.OutOrStdout())
		},
	}
	cmd.Flags().BoolVar(&checkOnly, "check", false, i18n.T("cli.update_flag_check"))
	cmd.Flags().StringVar(&skipVersion, "skip", "", i18n.T("cli.update_flag_skip"))
	return cmd
}
