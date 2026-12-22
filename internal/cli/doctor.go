package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
)

func newDoctorCommand(service *app.Service) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: i18n.T("cli.doctor_short"),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageError{i18n.T("cli.doctor_usage")}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			report, err := service.Doctor(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(report)
			}
			return printDoctor(cmd.OutOrStdout(), report)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, i18n.T("cli.doctor_flag_json"))
	return cmd
}

func printDoctor(out io.Writer, report app.DoctorReport) error {
	var body strings.Builder
	for _, tool := range report.Tools {
		status := tool.Version
		switch tool.Status {
		case "missing":
			status = i18n.T("cli.doctor_missing")
		case "error":
			status = i18n.T("cli.doctor_error")
		}
		if tool.Optional && tool.Status != "ok" {
			status += i18n.T("cli.doctor_optional")
		}
		if tool.Detail != "" {
			status += " — " + tool.Detail
		}
		fmt.Fprintf(&body, "%-8s %s\n", tool.Name, terminalText(status, false))
	}
	body.WriteString(i18n.T("cli.doctor_paths",
		report.Version, report.InstallKind, report.UpdateHint, report.Paths.Config, report.Paths.Library, report.Paths.Thumbs, report.Paths.Log, report.Paths.Runtime))
	if report.ConfigError != "" {
		fmt.Fprintln(&body, terminalText(report.ConfigError, false))
	}
	_, err := io.WriteString(out, body.String())
	return err
}
