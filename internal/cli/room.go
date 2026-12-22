package cli

import (
	"fmt"
	"math"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset-server/roomcmd"
	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
)

func newRoomCommand(service *app.Service) *cobra.Command {
	root := &cobra.Command{Use: "room", Short: i18n.T("cli.room_short")}
	serve := roomcmd.Serve("serve")
	serve.Args = roomArgs(0, 1)
	join := &cobra.Command{
		Use: i18n.T("cli.room_join_use"), Short: i18n.T("cli.room_join_short"),
		Args: roomArgs(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			guard, err := service.AcquireFrontendLock()
			if err != nil {
				return err
			}
			defer func() { _ = guard.Close() }()
			return service.JoinRoom(cmd.Context(), args[0], func(status string) {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), terminalText(status, false))
			})
		},
	}
	control := &cobra.Command{
		Use: i18n.T("cli.room_control_use"), Short: i18n.T("cli.room_control_short"),
		Args: roomArgs(2, 3),
		RunE: func(cmd *cobra.Command, args []string) error {
			action := args[1]
			var input string
			var position *float64
			switch action {
			case "play", "pause":
				if len(args) != 2 {
					return usageError{i18n.T("cli.room_play_pause_no_arg")}
				}
			case "seek":
				if len(args) != 3 {
					return usageError{i18n.T("cli.room_seek_need_sec")}
				}
				seconds, err := strconv.ParseFloat(args[2], 64)
				if err != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 || seconds > 7*24*3600 {
					return usageError{i18n.T("cli.room_seek_invalid")}
				}
				position = &seconds
			case "track":
				if len(args) != 3 {
					return usageError{i18n.T("cli.room_track_need_id")}
				}
				input = args[2]
			default:
				return usageError{i18n.T("cli.room_cmd_invalid")}
			}
			guard, err := service.AcquireFrontendLock()
			if err != nil {
				return err
			}
			defer func() { _ = guard.Close() }()
			return service.ControlRoom(cmd.Context(), args[0], action, input, position)
		},
	}
	root.AddCommand(serve, join, control)
	return root
}

func roomArgs(minimum, maximum int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) < minimum || len(args) > maximum {
			return usageError{i18n.T("cli.room_usage", cmd.UseLine())}
		}
		return nil
	}
}
