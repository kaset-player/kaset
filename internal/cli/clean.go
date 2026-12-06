package cli

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/app"
)

func newCleanCommand(service *app.Service) *cobra.Command {
	var confirm, asJSON bool
	cmd := &cobra.Command{
		Use: "clean", Short: "Playlistlerde bulunmayan indirmeleri listele veya temizle",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageError{"kullanım: kaset clean [--yes] [--json]"}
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
				_, writeErr := fmt.Fprintln(cmd.ErrOrStderr(), "Bu dosyaları silmek için kaset clean --yes çalıştırın.")
				return errors.Join(err, writeErr)
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&confirm, "yes", false, "Listelenen sahipsiz dosyaların silinmesini onayla")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Dosyaları JSON olarak yaz")
	return cmd
}
