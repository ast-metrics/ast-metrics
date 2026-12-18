package main

import (
	"context"
	"fmt"
	"os"

	"github.com/ast-metrics/ast-metrics/internal/command"
	"github.com/ast-metrics/ast-metrics/internal/report"
	ucli "github.com/urfave/cli/v3"
)

func doctorCommand() *ucli.Command {
	return &ucli.Command{
		Name: "doctor", Usage: "Check Git, project settings, test coverage files and the HTML report",
		Description: `Run from the project directory. Add --imports to inspect the whole
repository for imports that cannot be linked to local files.

Examples
  ast-metrics doctor
  ast-metrics doctor --config .ast-metrics.yml --imports`,
		Flags: []ucli.Flag{
			&ucli.StringFlag{Name: "config", Usage: "Read settings from this file"},
			&ucli.BoolFlag{Name: "imports", Usage: "Build the dependency graph and list external or unresolved imports"},
		},
		Action: func(_ context.Context, c *ucli.Command) error {
			if c.Args().Len() != 0 {
				return fmt.Errorf("run ast-metrics doctor from the project directory without file arguments")
			}
			return command.Doctor(os.Stdout, c.String("config"), c.Bool("imports"))
		},
	}
}

func openCommand() *ucli.Command {
	return &ucli.Command{
		Name: "open", Usage: "Open an existing HTML report in your browser", ArgsUsage: "[report-directory or index.html]",
		Description: `Use the HTML directory from your project settings or ast-metrics-html-report.
Pass a directory to open a report generated with --report-html.

Examples
  ast-metrics open
  ast-metrics open --print build/report`,
		Flags: []ucli.Flag{
			&ucli.StringFlag{Name: "config", Usage: "Find the HTML directory in this file"},
			&ucli.BoolFlag{Name: "print", Usage: "Print the full path without launching a browser"},
		},
		Action: func(_ context.Context, c *ucli.Command) error {
			if c.Args().Len() > 1 {
				return fmt.Errorf("pass one report directory or index.html file")
			}
			path, err := command.ReportIndex(c.Args().First(), c.String("config"))
			if err != nil {
				return err
			}
			if c.Bool("print") {
				_, err = fmt.Fprintln(os.Stdout, path)
				return err
			}
			return report.OpenHtmlReport(path)
		},
	}
}
