package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/app"
)

func playlistArgs(count int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) != count {
			return usageError{"kullanım: kaset playlist " + cmd.Use}
		}
		for i, arg := range args {
			args[i] = strings.TrimSpace(arg)
			if args[i] == "" {
				return usageError{"playlist adı veya video boş olamaz"}
			}
		}
		return nil
	}
}

func newPlaylistCommand(service *app.Service) *cobra.Command {
	root := &cobra.Command{Use: "playlist", Short: "Yerel playlistleri yönet"}
	var asJSON bool
	list := &cobra.Command{
		Use: "list", Short: "Playlistleri listele", Args: playlistArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			playlists, err := service.Playlists(cmd.Context())
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return json.NewEncoder(out).Encode(playlists)
			}
			for _, playlist := range playlists {
				if _, err := fmt.Fprintf(out, "%s\t%d şarkı\n", terminalText(playlist.Name, false), playlist.Count); err != nil {
					return err
				}
			}
			return nil
		},
	}
	list.Flags().BoolVar(&asJSON, "json", false, "Playlistleri JSON olarak yaz")
	root.AddCommand(list,
		&cobra.Command{
			Use: "create <ad>", Short: "Playlist oluştur", Args: playlistArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return service.CreatePlaylist(cmd.Context(), args[0])
			},
		},
		&cobra.Command{
			Use: "add <ad> <video-kimliği|url>", Short: "Playlist'e şarkı ekle", Args: playlistArgs(2),
			RunE: func(cmd *cobra.Command, args []string) error {
				return service.AddToPlaylist(cmd.Context(), args[0], args[1])
			},
		},
		&cobra.Command{
			Use: "remove <ad> <video-kimliği>", Short: "Playlist'ten şarkı çıkar", Args: playlistArgs(2),
			RunE: func(cmd *cobra.Command, args []string) error {
				return service.RemoveFromPlaylist(cmd.Context(), args[0], args[1])
			},
		},
	)
	addRemoteCommands(root, service)
	return root
}
