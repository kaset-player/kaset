package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
)

func newLibraryCommand(service *app.Service) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "library",
		Short: i18n.T("cli.library_short"),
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
		Use:   i18n.T("cli.library_add_use"),
		Short: i18n.T("cli.library_add_short"),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				return usageError{i18n.T("cli.library_add_usage")}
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
			if _, err := fmt.Fprint(cmd.OutOrStdout(), i18n.T("cli.library_add_done", terminalText(folder, false))); err != nil {
				return err
			}
			if summary != nil {
				_, err = fmt.Fprint(cmd.OutOrStdout(), i18n.T("cli.library_add_scan",
					summary.Added, summary.Updated, summary.Skipped, summary.Failed, summary.Missing))
				return err
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&noScan, "no-scan", false, i18n.T("cli.library_add_flag_noscan"))
	cmd.Flags().BoolVar(&asJSON, "json", false, i18n.T("cli.library_flag_json_result"))
	return cmd
}

func newLibraryRemoveFolderCommand(service *app.Service) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   i18n.T("cli.library_rm_use"),
		Short: i18n.T("cli.library_rm_short"),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				return usageError{i18n.T("cli.library_rm_usage")}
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
			_, err := fmt.Fprint(cmd.OutOrStdout(), i18n.T("cli.library_rm_done", terminalText(args[0], false)))
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, i18n.T("cli.library_flag_json_result"))
	return cmd
}

func newLibraryFoldersCommand(service *app.Service) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "folders",
		Short: i18n.T("cli.library_folders_short"),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageError{i18n.T("cli.library_folders_usage")}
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
				_, err := fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.library_folders_empty"))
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
	cmd.Flags().BoolVar(&asJSON, "json", false, i18n.T("cli.library_folders_flag_json"))
	return cmd
}

func newLibraryScanCommand(service *app.Service) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "scan",
		Short: i18n.T("cli.library_scan_short"),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageError{i18n.T("cli.library_scan_usage")}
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
			_, err = fmt.Fprint(cmd.OutOrStdout(), i18n.T("cli.library_scan_done",
				summary.Folders, summary.Added, summary.Updated, summary.Skipped, summary.Failed, summary.Missing))
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, i18n.T("cli.library_flag_json_result"))
	return cmd
}

func newLibrarySearchCommand(service *app.Service) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   i18n.T("cli.library_search_use"),
		Short: i18n.T("cli.library_search_short"),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return usageError{i18n.T("cli.library_search_usage")}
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
				_, err := fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.library_search_empty"))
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
	cmd.Flags().BoolVar(&asJSON, "json", false, i18n.T("cli.library_search_flag_json"))
	return cmd
}
