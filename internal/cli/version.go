package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/version"
)

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Kaset sürümünü göster",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), version.Number)
			return err
		},
	}
}
