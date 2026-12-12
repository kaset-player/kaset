package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/app"
)

func newLibraryCommand(service *app.Service) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "library",
		Short: "Yerel müzik klasörlerini ve kütüphaneyi yönet",
	}
	cmd.AddCommand(
		newLibraryAddFolderCommand(service),
		newLibraryRemoveFolderCommand(service),
		newLibraryFoldersCommand(service),
		newLibraryScanCommand(service),
		newLibrarySearchCommand(service),
	)
	return cmd
}

func newLibraryAddFolderCommand(service *app.Service) *cobra.Command {
	var asJSON, noScan bool
	cmd := &cobra.Command{
		Use:   "add-folder <klasör>",
		Short: "Yerel müzik klasörü ekle ve tara",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				return usageError{"kullanım: kaset library add-folder <klasör> [--no-scan] [--json]"}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			folder, err := service.AddLocalFolder(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			var summary *app.LocalScanSummary
			if !noScan {
				s, scanErr := service.ScanLocalFolders(cmd.Context())
				if scanErr != nil {
					return scanErr
				}
				summary = &s
			}
			if asJSON {
				payload := map[string]any{"folder": folder}
				if summary != nil {
					payload["scan"] = summary
				}
				return json.NewEncoder(cmd.OutOrStdout()).Encode(payload)
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Klasör eklendi: %s\n", terminalText(folder, false)); err != nil {
				return err
			}
			if summary != nil {
				_, err = fmt.Fprintf(cmd.OutOrStdout(),
					"Tarama tamamlandı: %d yeni, %d güncellendi, %d atlandı, %d hatalı, %d kayıp.\n",
					summary.Added, summary.Updated, summary.Skipped, summary.Failed, summary.Missing)
				return err
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&noScan, "no-scan", false, "Ekledikten sonra tarama yapma")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Sonucu JSON olarak yaz")
	return cmd
}

func newLibraryRemoveFolderCommand(service *app.Service) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "remove-folder <klasör>",
		Short: "Yerel müzik klasörünü listeden çıkar (dosyaları silmez)",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				return usageError{"kullanım: kaset library remove-folder <klasör> [--json]"}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := service.RemoveLocalFolder(cmd.Context(), args[0]); err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{"removed": args[0]})
			}
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "Klasör listeden çıkarıldı: %s\n", terminalText(args[0], false))
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Sonucu JSON olarak yaz")
	return cmd
}

func newLibraryFoldersCommand(service *app.Service) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "folders",
		Short: "Ekli yerel müzik klasörlerini listele",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageError{"kullanım: kaset library folders [--json]"}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			folders, err := service.LocalFolders(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(folders)
			}
			if len(folders) == 0 {
				_, err := fmt.Fprintln(cmd.OutOrStdout(), "Henüz yerel müzik klasörü eklenmedi.")
				return err
			}
			for _, f := range folders {
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), terminalText(f, false)); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Klasörleri JSON olarak yaz")
	return cmd
}

func newLibraryScanCommand(service *app.Service) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "scan",
		Short: "Ekli yerel müzik klasörlerini yeniden tara",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageError{"kullanım: kaset library scan [--json]"}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			summary, err := service.ScanLocalFolders(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(summary)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(),
				"%d klasör tarandı: %d yeni, %d güncellendi, %d atlandı, %d hatalı, %d kayıp.\n",
				summary.Folders, summary.Added, summary.Updated, summary.Skipped, summary.Failed, summary.Missing)
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Sonucu JSON olarak yaz")
	return cmd
}

func newLibrarySearchCommand(service *app.Service) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "search <sorgu>",
		Short: "Yerel kütüphanede internetsiz ara",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return usageError{"kullanım: kaset library search <sorgu> [--json]"}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			results, err := service.SearchLocal(cmd.Context(), strings.Join(args, " "))
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(results)
			}
			if len(results) == 0 {
				_, err := fmt.Fprintln(cmd.OutOrStdout(), "Yerel kütüphanede eşleşen şarkı bulunamadı.")
				return err
			}
			for _, r := range results {
				artist := terminalText(r.Artist, false)
				title := terminalText(r.Title, false)
				if artist != "" {
					if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s  %s — %s\n", r.ID, artist, title); err != nil {
						return err
					}
				} else {
					if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", r.ID, title); err != nil {
						return err
					}
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Sonuçları JSON olarak yaz")
	return cmd
}
