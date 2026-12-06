package cli

import (
	"fmt"
	"math"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/app"
	"github.com/kaset-player/kaset-server/roomcmd"
)

func newRoomCommand(service *app.Service) *cobra.Command {
	root := &cobra.Command{Use: "room", Short: "Arkadaşlarınla senkron dinle"}
	serve := roomcmd.Serve("serve")
	serve.Args = roomArgs(0, 1)
	join := &cobra.Command{
		Use: "join <davet>", Short: "Dinleme odasına katıl",
		Args: roomArgs(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return service.JoinRoom(cmd.Context(), args[0], func(status string) {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), terminalText(status, false))
			})
		},
	}
	control := &cobra.Command{
		Use: "control <sahip-bağlantısı> <play|pause|seek|track> [değer]", Short: "Odanın oynatmasını kontrol et",
		Args: roomArgs(2, 3),
		RunE: func(cmd *cobra.Command, args []string) error {
			action := args[1]
			var input string
			var position *float64
			switch action {
			case "play", "pause":
				if len(args) != 2 {
					return usageError{"play ve pause değer almaz"}
				}
			case "seek":
				if len(args) != 3 {
					return usageError{"seek için saniye belirt"}
				}
				seconds, err := strconv.ParseFloat(args[2], 64)
				if err != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 || seconds > 7*24*3600 {
					return usageError{"seek konumu geçersiz"}
				}
				position = &seconds
			case "track":
				if len(args) != 3 {
					return usageError{"track için video bağlantısı veya kimliği belirt"}
				}
				input = args[2]
			default:
				return usageError{"oda komutu play, pause, seek veya track olmalı"}
			}
			return service.ControlRoom(cmd.Context(), args[0], action, input, position)
		},
	}
	root.AddCommand(serve, join, control)
	return root
}

func roomArgs(minimum, maximum int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) < minimum || len(args) > maximum {
			return usageError{"kullanım: " + cmd.UseLine()}
		}
		return nil
	}
}
