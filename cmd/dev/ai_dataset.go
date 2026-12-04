package main

import (
	"context"
	"fmt"
	"os"

	"github.com/ast-metrics/ast-metrics/internal/command"
	"github.com/pterm/pterm"
	ucli "github.com/urfave/cli/v3"
)

func main() {
	root := &ucli.Command{
		Name:  "ai_dataset",
		Usage: "Generate a CSV dataset for AI training from source code",
		Flags: []ucli.Flag{
			&ucli.StringFlag{
				Name:     "output",
				Aliases:  []string{"o"},
				Usage:    "Output CSV file path (required)",
				Required: true,
			},
			&ucli.BoolFlag{
				Name:    "verbose",
				Aliases: []string{"v"},
				Usage:   "Enable verbose output for debugging",
			},
			&ucli.IntFlag{
				Name:    "max-files",
				Aliases: []string{"m"},
				Usage:   "Maximum number of files to process per language (0 = unlimited, default: 0)",
				Value:   0,
			},
			&ucli.IntFlag{
				Name:  "concurrency",
				Usage: "Number of concurrent file processors (default: number of CPU cores, use lower value to reduce memory usage)",
				Value: 0,
			},
		},
		ArgsUsage: "<directory>",
		Action: func(ctx context.Context, c *ucli.Command) error {
			if c.Args().Len() == 0 {
				return fmt.Errorf("usage: ai_dataset --output <file.csv> <directory>")
			}
			inputPath := c.Args().First()
			outputPath := c.String("output")
			verbose := c.Bool("verbose")
			maxFiles := c.Int("max-files")
			concurrency := c.Int("concurrency")

			cmd := command.NewAIDatasetCommand(inputPath, outputPath, verbose, maxFiles, concurrency)
			err := cmd.Execute()
			if err != nil {
				pterm.Error.Println(err.Error())
				return err
			}
			return nil
		},
	}

	if err := root.Run(context.Background(), os.Args); err != nil {
		pterm.Error.Println(err.Error())
		os.Exit(1)
	}
}
