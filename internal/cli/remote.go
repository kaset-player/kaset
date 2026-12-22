package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
)

func addRemoteCommands(root *cobra.Command, service *app.Service) {
	var name string
	var offline, off, importJSON, syncJSON bool
	importCmd := &cobra.Command{
		Use: i18n.T("cli.playlist_import_use"), Short: i18n.T("cli.playlist_import_short"), Args: playlistArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			saved, err := service.ImportPlaylist(cmd.Context(), args[0], name, offline)
			if saved == "" {
				return err
			}
			if importJSON {
				return errors.Join(err, json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]string{"name": saved}))
			}
			_, writeErr := fmt.Fprintln(cmd.OutOrStdout(), terminalText(saved, false))
			return errors.Join(err, writeErr)
		},
	}
	importCmd.Flags().StringVar(&name, "name", "", i18n.T("cli.playlist_import_flag_name"))
	importCmd.Flags().BoolVar(&offline, "offline", false, i18n.T("cli.playlist_import_flag_offline"))
	importCmd.Flags().BoolVar(&importJSON, "json", false, i18n.T("cli.playlist_import_flag_json"))
	syncCmd := &cobra.Command{
		Use: i18n.T("cli.playlist_sync_use"), Short: i18n.T("cli.playlist_sync_short"), Args: playlistArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			result, err := service.SyncPlaylist(cmd.Context(), args[0])
			if result.Missing == nil && err != nil {
				return err
			}
			if syncJSON {
				return errors.Join(err, json.NewEncoder(cmd.OutOrStdout()).Encode(result))
			}
			_, writeErr := fmt.Fprint(cmd.OutOrStdout(), i18n.T("cli.playlist_sync_output", result.Added, strings.Join(result.Missing, ", ")))
			return errors.Join(err, writeErr)
		},
	}
	syncCmd.Flags().BoolVar(&syncJSON, "json", false, i18n.T("cli.playlist_sync_flag_json"))
	offlineCmd := &cobra.Command{
		Use: i18n.T("cli.playlist_offline_use"), Short: i18n.T("cli.playlist_offline_short"), Args: playlistArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return service.SetPlaylistOffline(cmd.Context(), args[0], !off)
		},
	}
	offlineCmd.Flags().BoolVar(&off, "off", false, i18n.T("cli.playlist_offline_flag_off"))
	root.AddCommand(importCmd, syncCmd, offlineCmd, &cobra.Command{
		Use: i18n.T("cli.playlist_export_use"), Short: i18n.T("cli.playlist_export_short"), Args: playlistArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return service.ExportPlaylist(cmd.Context(), args[0], cmd.OutOrStdout())
		},
	})
}
