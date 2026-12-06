package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/app"
)

func newSearchCommand(service *app.Service) *cobra.Command {
	var limit int
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "search <sorgu>",
		Short: "YouTube’da ara",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				return usageError{"kullanım: kaset search \"sorgu\""}
			}
			if cmd.Flags().Changed("limit") && limit < 1 {
				return usageError{"--limit pozitif olmalı"}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			requested := 0
			if cmd.Flags().Changed("limit") {
				requested = limit
			}
			results, err := service.Search(cmd.Context(), args[0], requested)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return json.NewEncoder(out).Encode(results)
			}
			if len(results) == 0 {
				_, err := fmt.Fprintln(out, "Sonuç bulunamadı.")
				return err
			}
			for _, result := range results {
				title := result.Title
				if result.Artist != "" {
					title += " — " + result.Artist
				}
				if _, err := fmt.Fprintf(out, "%s\t%s\n", terminalText(result.ID, false), terminalText(title, false)); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", app.DefaultSearchLimit, "En fazla sonuç sayısı (yapılandırmayı geçersiz kılar)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Sonuçları JSON olarak yaz")
	return cmd
}
