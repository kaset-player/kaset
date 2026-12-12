package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/app"
)

func newUpdateCommand(service *app.Service) *cobra.Command {
	var checkOnly bool
	var skipVersion string
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Yeni Kaset sürümünü kontrol et veya uygula",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageError{"kullanım: kaset update [--check] [--skip SÜRÜM]"}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if skipVersion != "" {
				if err := service.SkipUpdate(skipVersion); err != nil {
					return err
				}
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "%s sürüm bildirimi gizlendi (kritik sürümler gizlenmez).\n", skipVersion)
				return err
			}
			if checkOnly {
				res, err := service.CheckUpdate(cmd.Context(), true)
				if err != nil {
					return err
				}
				if !res.Available || res.Manifest == nil {
					_, err := fmt.Fprintf(cmd.OutOrStdout(), "Kaset güncel (%s).\n", res.CurrentVersion)
					return err
				}
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "Yeni sürüm %s mevcut (önem: %s). Güncellemek için: kaset update\n", res.Manifest.Version, res.Manifest.Severity)
				return err
			}
			return service.ApplyUpdate(cmd.Context(), cmd.OutOrStdout())
		},
	}
	cmd.Flags().BoolVar(&checkOnly, "check", false, "Yalnızca yeni sürümü kontrol et")
	cmd.Flags().StringVar(&skipVersion, "skip", "", "Belirtilen sürümün bildirimini gizle")
	return cmd
}
