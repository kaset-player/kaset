package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
)

func playlistArgs(count int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) != count {
			return usageError{i18n.T("cli.playlist_usage", cmd.Use)}
		}
		for i, arg := range args {
			args[i] = strings.TrimSpace(arg)
			if args[i] == "" {
				return usageError{i18n.T("cli.playlist_empty_arg")}
			}
		}
		return nil
	}
}

func newPlaylistCommand(service *app.Service) *cobra.Command {
	root := &cobra.Command{Use: "playlist", Short: i18n.T("cli.playlist_short")}
	var asJSON bool
	list := &cobra.Command{
		Use: "list", Short: i18n.T("cli.playlist_list_short"), Args: playlistArgs(0),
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
				if _, err := fmt.Fprint(out, i18n.T("cli.playlist_track_count", terminalText(playlist.Name, false), playlist.Count)); err != nil {
					return err
				}
			}
			return nil
		},
	}
	list.Flags().BoolVar(&asJSON, "json", false, i18n.T("cli.playlist_list_flag_json"))
	root.AddCommand(list,
		&cobra.Command{
			Use: i18n.T("cli.playlist_create_use"), Short: i18n.T("cli.playlist_create_short"), Args: playlistArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return service.CreatePlaylist(cmd.Context(), args[0])
			},
		},
		&cobra.Command{
			Use: i18n.T("cli.playlist_add_use"), Short: i18n.T("cli.playlist_add_short"), Args: playlistArgs(2),
			RunE: func(cmd *cobra.Command, args []string) error {
				return service.AddToPlaylist(cmd.Context(), args[0], args[1])
			},
		},
		&cobra.Command{
			Use: i18n.T("cli.playlist_rm_use"), Short: i18n.T("cli.playlist_rm_short"), Args: playlistArgs(2),
			RunE: func(cmd *cobra.Command, args []string) error {
				return service.RemoveFromPlaylist(cmd.Context(), args[0], args[1])
			},
		},
	)
	addRemoteCommands(root, service)
	return root
}
