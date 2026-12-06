package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/app"
)

func addRemoteCommands(root *cobra.Command, service *app.Service) {
	var name string
	var offline, off, importJSON, syncJSON bool
	importCmd := &cobra.Command{
		Use: "import <youtube-playlist-url>", Short: "YouTube playlist'ini içe aktar", Args: playlistArgs(1),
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
	importCmd.Flags().StringVar(&name, "name", "", "Yerel playlist adı")
	importCmd.Flags().BoolVar(&offline, "offline", false, "Şarkıları da indir")
	importCmd.Flags().BoolVar(&importJSON, "json", false, "İçe aktarılan adı JSON olarak yaz")
	syncCmd := &cobra.Command{
		Use: "sync <ad>", Short: "YouTube playlist'indeki yeni şarkıları ekle", Args: playlistArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			result, err := service.SyncPlaylist(cmd.Context(), args[0])
			if result.Missing == nil && err != nil {
				return err
			}
			if syncJSON {
				return errors.Join(err, json.NewEncoder(cmd.OutOrStdout()).Encode(result))
			}
			_, writeErr := fmt.Fprintf(cmd.OutOrStdout(), "Eklenen: %d\nYouTube'da görünmeyen: %s\n", result.Added, strings.Join(result.Missing, ", "))
			return errors.Join(err, writeErr)
		},
	}
	syncCmd.Flags().BoolVar(&syncJSON, "json", false, "Senkronizasyon raporunu JSON olarak yaz")
	offlineCmd := &cobra.Command{
		Use: "offline <ad>", Short: "Playlist'i offline kullanıma hazırla", Args: playlistArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return service.SetPlaylistOffline(cmd.Context(), args[0], !off)
		},
	}
	offlineCmd.Flags().BoolVar(&off, "off", false, "Otomatik indirmeyi kapat")
	root.AddCommand(importCmd, syncCmd, offlineCmd, &cobra.Command{
		Use: "export <ad>", Short: "Playlist'i M3U olarak yaz", Args: playlistArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return service.ExportPlaylist(cmd.Context(), args[0], cmd.OutOrStdout())
		},
	})
}
