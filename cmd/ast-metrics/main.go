package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"strings"
	"sync"

	"github.com/ast-metrics/ast-metrics/internal/cli"
	"github.com/ast-metrics/ast-metrics/internal/command"
	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/cpp"
	"github.com/ast-metrics/ast-metrics/internal/engine/csharp"
	"github.com/ast-metrics/ast-metrics/internal/engine/golang"
	"github.com/ast-metrics/ast-metrics/internal/engine/java"
	"github.com/ast-metrics/ast-metrics/internal/engine/php"
	"github.com/ast-metrics/ast-metrics/internal/engine/python"
	"github.com/ast-metrics/ast-metrics/internal/engine/rattle"
	"github.com/ast-metrics/ast-metrics/internal/engine/ruby"
	"github.com/ast-metrics/ast-metrics/internal/engine/rust"
	"github.com/ast-metrics/ast-metrics/internal/engine/typescript"
	mcpserver "github.com/ast-metrics/ast-metrics/internal/mcp"
	"github.com/ast-metrics/ast-metrics/internal/watcher"
	"github.com/pterm/pterm"
	"github.com/sirupsen/logrus"
	ucli "github.com/urfave/cli/v3"
	osterm "golang.org/x/term"
)

var (
	// Current version. Managed by goreleaser during build
	// @see https://goreleaser.com/cookbooks/using-main.version/
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

// hasTerminal reports whether a human can both drive and read a full-screen
// interface: stdin carries the keystrokes, stdout carries the drawing. A pipe
// on either end rules the dashboard out, so a CI job, a redirection or a tool
// driving the CLI never gets escape sequences it cannot use.
//
// It is a variable so the tests can decide what the terminal looks like: a test
// binary never runs attached to one.
var hasTerminal = func() bool {
	return osterm.IsTerminal(int(os.Stdin.Fd())) && osterm.IsTerminal(int(os.Stdout.Fd()))
}

// plainOutputForced reports whether plain output was explicitly asked for.
//
// --tui and --non-interactive are declared once, on the root command, and are
// persistent: reading them from a subcommand honours "ast-metrics --tui analyze
// ." and "ast-metrics analyze --tui ." alike. --ci belongs to analyze only, and
// reading it from the root command simply yields false.
func plainOutputForced(c *ucli.Command) bool {
	return c.Bool("non-interactive") || c.Bool("ci")
}

// isInteractiveSession reports whether a command should show the full-screen
// dashboard.
//
// The dashboard is opt-in: ast-metrics is run far more often from a script, a
// CI job or an editor than watched live, so commands print plain output and
// --tui is what asks for the dashboard.
func isInteractiveSession(c *ucli.Command) bool {
	if plainOutputForced(c) {
		return false
	}

	if !c.Bool("tui") {
		return false
	}

	if !hasTerminal() {
		warnOnce("--tui needs a terminal on both stdin and stdout; falling back to plain output")
		return false
	}

	return true
}

// shouldShowWelcomeScreen reports whether "ast-metrics", typed with no command
// at all, should open the welcome screen. Nothing was asked for and someone is
// watching, so a menu is more useful than a help page; anything piped or
// scripted gets the help page instead.
func shouldShowWelcomeScreen(c *ucli.Command) bool {
	return !plainOutputForced(c) && hasTerminal()
}

// warnIfNonInteractiveFlagUsed prints a deprecation notice when
// --non-interactive is seen: plain output is now the default, so the flag only
// forces what already happens, but scripts that pass it must keep working.
func warnIfNonInteractiveFlagUsed(c *ucli.Command) {
	if !c.Bool("non-interactive") {
		return
	}

	warnOnce("[DEPRECATION] --non-interactive is the default behaviour now and will be removed in a future release. Use --tui to ask for the full-screen dashboard.")
}

// warnOnce prints a warning on stderr, once per message and per run. The
// interactivity helpers are called from several places, and the welcome screen
// re-runs the application in-process, which would otherwise repeat the same
// notice on every command.
var warnedMessages sync.Map

func warnOnce(message string) {
	if _, alreadyWarned := warnedMessages.LoadOrStore(message, true); alreadyWarned {
		return
	}

	cli.PrintWarningTo(os.Stderr, message)
}

// welcomeCommandArgs builds the command line the welcome screen runs for the
// entry the user picked.
//
// It adds --tui, because reaching a command through the menu is a full-screen
// session by definition: the results belong on screen, not in a scrollback the
// menu is about to paint over. Typing "ast-metrics analyze ." directly stays
// plain and gives the shell back, which is the whole point of the default.
//
// The flag goes before the command name, where it reads as what it is, a
// decision about the session rather than about the command; it is harmless for
// the commands that ignore it.
func welcomeCommandArgs(appName string, result cli.WelcomeResult) []string {
	args := []string{appName, "--tui", result.Command}
	return append(args, result.Args...)
}

// isTerminalOutput reports whether stdout is a terminal, which is the only thing
// that decides whether colour is meaningful. It is deliberately independent from
// the interactive interface: a non-interactive run in a terminal still deserves
// colours, and an interactive-looking run whose output is redirected does not.
func isTerminalOutput() bool {
	return osterm.IsTerminal(int(os.Stdout.Fd()))
}

func main() {

	logrus.SetLevel(logrus.TraceLevel)

	// Create a temporary directory
	build, err := os.MkdirTemp("", "ast-metrics")
	if err != nil {
		logrus.Error(err)
	}
	defer os.RemoveAll(build)

	// Prepare accepted languages
	runnerPhp := php.PhpRunner{}
	runnerGolang := golang.GolangRunner{}
	runnerPython := python.PythonRunner{}
	runnerRust := rust.RustRunner{}
	runnerRattle := rattle.RattleRunner{}
	runnerTypeScript := typescript.TypeScriptRunner{}
	runnerJava := java.JavaRunner{}
	runnerCSharp := csharp.CSharpRunner{}
	runnerCpp := cpp.CppRunner{}
	runnerRuby := ruby.RubyRunner{}
	runners := []engine.Engine{&runnerPhp, &runnerGolang, &runnerPython, &runnerRust, &runnerRattle, &runnerTypeScript, &runnerJava, &runnerCSharp, &runnerCpp, &runnerRuby}

	root := newRootCommand(runners)
	for _, cmd := range root.Commands {
		// Only analyze has a dashboard: elsewhere --tui would be a promise
		// the command does not keep.
		if cmd.Name != "analyze" && len(cmd.Commands) == 0 {
			cmd.CustomHelpTemplate = helpWithoutGlobals
		}
	}
	if err := root.Run(context.Background(), os.Args); err != nil {
		var name string
		if args := root.Args(); args != nil {
			name = args.First()
		}
		if name != "" {
			name = " " + name
		}
		fmt.Fprintf(os.Stderr, "ast-metrics%s: %v\n", name, err)
		os.Exit(1)
	}
}

// helpWithoutGlobals is the help of a command, less the options of the root.
var helpWithoutGlobals = strings.Replace(ucli.CommandHelpTemplate,
	`{{if .VisiblePersistentFlags}}

GLOBAL OPTIONS:{{template "visiblePersistentFlagTemplate" .}}{{end}}`, "", 1)

// newRootCommand builds the command tree.
//
// It builds a new one on every call because a command carries the values parsed
// for its flags: the welcome screen runs several commands in a row, and reusing
// a single tree would both leak the flags of one invocation into the next and
// re-enter a command that is still running.
func newRootCommand(runners []engine.Engine) *ucli.Command {
	return &ucli.Command{
		Name:    "ast-metrics",
		Usage:   "Static code analysis tool",
		Suggest: true,
		Flags: []ucli.Flag{
			&ucli.BoolFlag{
				Name: "tui",
				// No short alias: "-i" used to mean --non-interactive, and
				// giving it the opposite meaning would silently flip the
				// behaviour of the scripts that already pass it.
				Aliases: []string{"interactive"},
				Usage:   "Show the full-screen dashboard instead of plain output",
			},
			&ucli.BoolFlag{
				Name:  "non-interactive",
				Usage: "Deprecated: plain output is the default now, this flag only forces it",
				// Still accepted, with a warning: not worth a line of help.
				Hidden: true,
			},
		},
		Before: func(ctx context.Context, c *ucli.Command) (context.Context, error) {
			// Colour follows the output stream, not the interface: a redirected
			// or piped stream gets plain text, and a terminal keeps its colours
			// even when the interactive interface is disabled.
			if !isTerminalOutput() {
				pterm.DisableColor()
			}

			warnIfNonInteractiveFlagUsed(c)

			return ctx, nil
		},
		Action: func(ctx context.Context, c *ucli.Command) error {
			if !shouldShowWelcomeScreen(c) {
				// Nothing to drive the menu with: print banner + help
				fmt.Println(cli.RenderBanner(version))
				return ucli.ShowAppHelp(c)
			}

			// Interactive: show welcome screen in a loop
			var lastError string
			for {
				result := cli.ShowWelcomeScreen(version, lastError)
				lastError = "" // reset after displaying

				if result.Command == "quit" {
					return nil
				}

				// Clear the main screen buffer so previous command output
				// doesn't accumulate (the welcome alt-screen restores the
				// main buffer on exit, which still holds old output).
				fmt.Print("\033[H\033[2J")

				if result.Command == "help" {
					_ = ucli.ShowAppHelp(c)
					fmt.Println()
					cli.PressAnyKeyToContinue()
					continue
				}

				cmdErr := newRootCommand(runners).Run(ctx, welcomeCommandArgs(c.Name, result))

				// Commands that have their own interactive TUI: no pause needed
				switch result.Command {
				case "analyze", "ci":
					if cmdErr != nil {
						lastError = cmdErr.Error()
					}
				default:
					// For commands that print output, show the error inline
					// and pause so the user can read before returning.
					if cmdErr != nil {
						cli.PrintError(cmdErr.Error())
					}
					fmt.Println()
					cli.PressAnyKeyToContinue()
				}
			}
		},
		Commands: []*ucli.Command{
			doctorCommand(), openCommand(),
			{
				Name:    "analyze",
				Aliases: []string{"a"},
				Usage:   "Start analyzing the project",
				Flags: []ucli.Flag{
					&ucli.BoolFlag{
						Name:     "verbose",
						Aliases:  []string{"v"},
						Usage:    "Enable verbose mode",
						Category: "Global options",
					},
					&ucli.StringSliceFlag{
						Name:     "exclude",
						Usage:    "Regular expression to exclude files from analysis",
						Category: "File selection",
					},
					&ucli.BoolFlag{
						Name:     "brief",
						Usage:    "Print a short summary with three places to start instead of every metric",
						Category: "Report",
					},
					// Summary report, printed on stdout. It is the report you
					// get when you ask for no other one.
					&ucli.BoolFlag{
						Name:     "report-summary",
						Usage:    "Print a summary of the analysis on the standard output. Use --report-summary=false to silence it",
						Value:    true,
						Category: "Report",
					},
					// HTML report
					&ucli.StringFlag{
						Name:     "report-html",
						Usage:    "Generate an HTML report",
						Category: "Report",
					},
					&ucli.BoolFlag{
						Name:     "open-html",
						Usage:    "Automatically open HTML report in browser",
						Category: "Report",
					},
					// Markdown report
					&ucli.StringFlag{
						Name:     "report-markdown",
						Usage:    "Generate an Markdown report file",
						Category: "Report",
					},
					// JSON report
					&ucli.StringFlag{
						Name:     "report-json",
						Usage:    "Generate a report in JSON format",
						Category: "Report",
					},
					&ucli.BoolFlag{
						Name:     "report-json-functions",
						Usage:    "Add a row per function to each file of the JSON report",
						Category: "Report",
					},
					// OpenMetrics report
					// https://github.com/prometheus/OpenMetrics/blob/main/specification/OpenMetrics.md
					&ucli.StringFlag{
						Name:     "report-openmetrics",
						Usage:    "Generate a report in OpenMetrics format",
						Category: "Report",
					},
					// SARIF report
					&ucli.StringFlag{
						Name:     "report-sarif",
						Usage:    "Generate a report in SARIF format (2.1.0)",
						Category: "Report",
					},
					&ucli.StringFlag{
						Name:     "sarif-max-level",
						Usage:    "Cap the level of the SARIF results: error, warning or note. GitHub code scanning fails its own pull request check on new error level alerts, whatever the quality gate decided",
						Category: "Report",
					},
					// Watch mode
					&ucli.BoolFlag{
						Name:     "watch",
						Usage:    "Re-run the analysis when files change",
						Category: "Global options",
					},
					// CI mode (alias of --non-interactive, --report-html and --report-markdown)
					&ucli.BoolFlag{
						Name:     "ci",
						Usage:    "Enable CI mode",
						Category: "Global options",
					},
					// Configuration
					&ucli.StringFlag{
						Name:     "config",
						Usage:    "Load configuration from file",
						Category: "Configuration",
					},
					// Diff mode (comparaison between current branch and another one or commit)
					&ucli.StringFlag{
						Name:     "compare-with",
						Aliases:  []string{"base"},
						Usage:    "Compare with another Git branch or commit",
						Category: "Global options",
					},
					// Profiling (with pprof)
					&ucli.BoolFlag{
						Name:     "profile",
						Usage:    "Generate a profiling reports into files ast-metrics.cpu and ast-metrics.mem",
						Category: "Global options",
					},
					&ucli.BoolFlag{
						Name:     "architecture",
						Usage:    "Read the architecture from the imports: components, layers, and the dependencies that run against them. On by default, in the terminal and in the HTML report; asked for without an HTML report, it is written to " + command.ArchitecturePage + ". --architecture=false leaves it out",
						Value:    true,
						Category: "Analysis",
					},
					&ucli.BoolFlag{
						Name:     "history",
						Usage:    "Tell how the architecture and the numbers of the report got there over the last year: components born, renamed, merged or split, the commit behind each dependency against the layers, and the trends. The first run reads a year of commits",
						Category: "Analysis",
					},
					&ucli.BoolFlag{
						Name:     "classify",
						Usage:    "Classify the classes by role with the local AI models",
						Category: "Analysis",
					},
					&ucli.StringFlag{
						Name:     "architecture-rules",
						Usage:    "Write the architecture as instructions for a team or a coding agent to this file (paste them in CLAUDE.md or AGENTS.md)",
						Category: "Analysis",
					},
					// Extra file extensions per language
					&ucli.StringFlag{
						Name:     "php-extensions",
						Usage:    "Extra file extensions for PHP (comma-separated, e.g. .inc,.module)",
						Category: "File selection",
					},
					&ucli.StringFlag{
						Name:     "go-extensions",
						Usage:    "Extra file extensions for Go (comma-separated)",
						Category: "File selection",
					},
					&ucli.StringFlag{
						Name:     "python-extensions",
						Usage:    "Extra file extensions for Python (comma-separated)",
						Category: "File selection",
					},
					&ucli.StringFlag{
						Name:     "rust-extensions",
						Usage:    "Extra file extensions for Rust (comma-separated)",
						Category: "File selection",
					},
					&ucli.StringFlag{
						Name:     "typescript-extensions",
						Usage:    "Extra file extensions for TypeScript (comma-separated)",
						Category: "File selection",
					},
					&ucli.StringFlag{
						Name:     "java-extensions",
						Usage:    "Extra file extensions for Java (comma-separated)",
						Category: "File selection",
					},
					&ucli.StringFlag{
						Name:     "csharp-extensions",
						Usage:    "Extra file extensions for C# (comma-separated)",
						Category: "File selection",
					},
					&ucli.StringFlag{Name: "cpp-extensions", Usage: "Extra file extensions for C++ (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "ruby-extensions", Usage: "Extra file extensions for Ruby (comma-separated)", Category: "File selection"},
				},
				Action: func(ctx context.Context, c *ucli.Command) error {

					// get option --verbose
					if c.Bool("verbose") {
						logrus.SetLevel(logrus.DebugLevel)
					}

					// get option --profile
					profile := c.Bool("profile")
					if profile {
						cpufile := "ast-metrics.cpu"
						memfile := "ast-metrics.mem"
						f, err := os.Create(cpufile)
						if err != nil {
							logrus.Fatal("could not create CPU profile: ", err)
						}
						defer f.Close() // error handling omitted for example
						if err := pprof.StartCPUProfile(f); err != nil {
							logrus.Fatal("could not start CPU profile: ", err)
						}
						defer pprof.StopCPUProfile()

						f, err = os.Create(memfile)
						if err != nil {
							logrus.Fatal("could not create memory profile: ", err)
						}
						defer f.Close() // error handling omitted for example
						runtime.GC()    // get up-to-date statistics
						if err := pprof.WriteHeapProfile(f); err != nil {
							logrus.Fatal("could not write memory profile: ", err)
						}
					}

					// The dashboard is opt-in and needs a terminal to drive it:
					// plain output is the default, and --tui is what turns it on.
					warnIfNonInteractiveFlagUsed(c)
					isInteractive := isInteractiveSession(c)

					// Stdout
					outWriter := bufio.NewWriter(os.Stdout)

					// Prepare configuration object
					config := configuration.NewConfiguration()

					// Load configuration file
					loader := configuration.NewConfigurationLoader()
					if c.String("config") != "" {
						loader.FilenameToChecks = []string{c.String("config")}
					}

					config, err := loader.Loads(config)
					if err != nil {
						cli.PrintError("Cannot load configuration file: " + err.Error())
					}

					// If no configuration file is found, we ask the user to select a file or take it from arguments

					// If paths are provided in arguments, we use them
					paths := c.Args()
					pathsSlice := make([]string, paths.Len())
					for i := 0; i < paths.Len(); i++ {
						pathsSlice[i] = paths.Get(i)
					}
					if c.Args().Len() == 0 {
						if config.SourcesToAnalyzePath == nil || len(config.SourcesToAnalyzePath) == 0 {
							if isInteractive {
								// we try to ask the user to select a file
								pathsSlice = cli.AskUserToSelectFile()
							}
						} else {
							// Resolve config-sourced paths to absolute (verify existence, clean)
							err := config.SetSourcesToAnalyzePath(config.SourcesToAnalyzePath)
							if err != nil {
								return err
							}
						}
					} else {
						if len(pathsSlice) == 0 && (config.SourcesToAnalyzePath == nil || len(config.SourcesToAnalyzePath) == 0) {
							cli.PrintError("Please provide a path to analyze")
							return nil
						}
						err := config.SetSourcesToAnalyzePath(pathsSlice)
						if err != nil {
							return err
						}
					}

					// Exclude patterns
					if len(config.ExcludePatterns) == 0 {
						excludePatterns := c.StringSlice("exclude")
						if len(excludePatterns) > 0 {
							config.SetExcludePatterns(excludePatterns)
						}
					}

					// Merge extra file extensions from CLI flags into config
					mergeExtensionFlags(c, config)

					// The architecture is read unless it is turned off; its history
					// and the AI classifier take asking, to keep the default fast.
					config.History = c.Bool("history")
					config.Architecture = c.Bool("architecture") || config.History
					config.ArchitecturePage = c.IsSet("architecture") && c.Bool("architecture") || config.History
					config.Classify = c.Bool("classify")
					config.ArchitectureRules = c.String("architecture-rules")

					// Reports
					if c.String("report-html") != "" {
						config.Reports.Html = c.String("report-html")
					}
					if c.String("report-markdown") != "" {
						config.Reports.Markdown = c.String("report-markdown")
					}
					if c.String("report-json") != "" {
						config.Reports.Json = c.String("report-json")
					}
					if c.Bool("report-json-functions") {
						config.Reports.JsonFunctions = true
					}
					if c.String("report-openmetrics") != "" {
						config.Reports.OpenMetrics = c.String("report-openmetrics")
					}
					if c.String("report-sarif") != "" {
						config.Reports.Sarif = c.String("report-sarif")
					}
					if c.String("sarif-max-level") != "" {
						config.Reports.SarifMaxLevel = c.String("sarif-max-level")
					}
					if c.Bool("open-html") {
						config.Reports.OpenHtml = true
					}
					// The summary is enabled by default, so it is only worth
					// touching the configuration when the flag was given: an
					// untouched flag must not override the configuration file.
					if c.IsSet("report-summary") {
						wantsSummary := c.Bool("report-summary")
						config.Reports.Summary = &wantsSummary
					}

					// CI mode
					if c.Bool("ci") {
						cli.PrintWarning("[DEPRECATION] The --ci option for 'analyze' is deprecated. Please use the dedicated command: ast-metrics ci")
						if config.Reports.Html == "" {
							config.Reports.Html = "ast-metrics-html-report"
						}
						if config.Reports.Markdown == "" {
							config.Reports.Markdown = "ast-metrics-markdown-report.md"
						}
						if config.Reports.Json == "" {
							config.Reports.Json = "ast-metrics-report.json"
						}
						if config.Reports.OpenMetrics == "" {
							// we don't prefix the file with ast-metrics- because "metrics.txt" is a common filename for CI
							// @see https://docs.gitlab.com/ee/ci/testing/metrics_reports.html
							config.Reports.OpenMetrics = "metrics.txt"
						}
						if config.Reports.Sarif == "" {
							config.Reports.Sarif = "ast-metrics-report.sarif"
						}
						// isInteractive is already false here: isInteractiveSession
						// takes --ci into account.
					}

					// Compare with
					if c.String("compare-with") != "" {
						config.CompareWith = c.String("compare-with")
					}

					// Run command
					command := command.NewAnalyzeCommand(config, outWriter, runners, isInteractive)
					command.Brief = c.Bool("brief") && !c.Bool("ci")

					// Watch mode
					config.Watching = c.Bool("watch")
					if err := watcher.NewCommandWatcher(config).Start(command); err != nil {
						cli.PrintError("Cannot watch files: " + err.Error())
					}

					// Execute command
					if err := command.Execute(); err != nil {
						return err
					}

					return nil
				},
			},
			{
				Name:    "clean",
				Aliases: []string{"c"},
				Usage:   "Clean workdir",
				Action: func(ctx context.Context, c *ucli.Command) error {
					// Run command
					config := configuration.NewConfiguration()
					command := command.NewCleanCommand(config.Storage)
					err := command.Execute()
					if err != nil {
						return err
					}
					return nil
				},
			},
			{
				Name:    "self-update",
				Aliases: []string{"u"},
				Usage:   "Update current binary",
				Action: func(ctx context.Context, c *ucli.Command) error {
					// Run command
					command := command.NewSelfUpdateCommand(version)
					err := command.Execute()
					if err != nil {
						return err
					}
					return nil
				},
			},
			{
				Name:  "ruleset",
				Usage: "Manage requirement rulesets",
				Commands: []*ucli.Command{
					{
						Name:  "list",
						Usage: "List available rulesets",
						Action: func(ctx context.Context, c *ucli.Command) error {
							command := command.NewRulesetListCommand()
							return command.Execute()
						},
					},
					{
						Name:  "show",
						Usage: "Show rules inside a ruleset",
						Action: func(ctx context.Context, c *ucli.Command) error {
							if c.Args().Len() == 0 {
								return fmt.Errorf("usage: ast-metrics ruleset show <name>")
							}
							name := c.Args().First()
							command := command.NewRulesetShowCommand(name)
							return command.Execute()
						},
					},
					{
						Name:  "add",
						Usage: "Add all rules from a ruleset to the configuration file",
						Action: func(ctx context.Context, c *ucli.Command) error {
							if c.Args().Len() == 0 {
								return fmt.Errorf("usage: ast-metrics ruleset add <name>")
							}
							name := c.Args().First()
							command := command.NewRulesetAddCommand(name)
							return command.Execute()
						},
					},
				},
			},
			{
				Name:    "version",
				Aliases: []string{"v"},
				Usage:   "Print version information",
				Action: func(ctx context.Context, c *ucli.Command) error {
					// Run command
					command := command.NewVersionCommand(version)
					err := command.Execute()
					if err != nil {
						return err
					}
					return nil
				},
			},
			{
				Name:    "lint",
				Aliases: []string{"l"},
				Usage:   "Run analysis and print lint (requirements) only",
				Flags: []ucli.Flag{
					&ucli.BoolFlag{Name: "verbose", Aliases: []string{"v"}, Usage: "Enable verbose mode", Category: "Global options"},
					&ucli.StringSliceFlag{Name: "exclude", Usage: "Regular expression to exclude files from analysis", Category: "File selection"},
					&ucli.StringFlag{Name: "config", Usage: "Load configuration from file", Category: "Configuration"},
					&ucli.StringFlag{Name: "baseline", Usage: "Path to the baseline file used to ignore pre-existing violations (default: .ast-metrics-baseline.yaml if it exists)", Category: "Configuration"},
					&ucli.StringFlag{Name: "report-sarif", Usage: "Write lint violations as SARIF 2.1.0 to the given file", Category: "Report"},
					&ucli.StringFlag{Name: "sarif-max-level", Usage: "Cap the level of the SARIF results: error, warning or note", Category: "Report"},
					&ucli.StringFlag{Name: "php-extensions", Usage: "Extra file extensions for PHP (comma-separated, e.g. .inc,.module)", Category: "File selection"},
					&ucli.StringFlag{Name: "go-extensions", Usage: "Extra file extensions for Go (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "python-extensions", Usage: "Extra file extensions for Python (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "rust-extensions", Usage: "Extra file extensions for Rust (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "typescript-extensions", Usage: "Extra file extensions for TypeScript (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "java-extensions", Usage: "Extra file extensions for Java (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "csharp-extensions", Usage: "Extra file extensions for C# (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "cpp-extensions", Usage: "Extra file extensions for C++ (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "ruby-extensions", Usage: "Extra file extensions for Ruby (comma-separated)", Category: "File selection"},
				},
				Action: func(ctx context.Context, c *ucli.Command) error {
					if c.Bool("verbose") {
						logrus.SetLevel(logrus.DebugLevel)
					}
					outWriter := bufio.NewWriter(os.Stdout)
					config := configuration.NewConfiguration()
					loader := configuration.NewConfigurationLoader()
					if c.String("config") != "" {
						loader.FilenameToChecks = []string{c.String("config")}
					}
					cfg, err := loader.Loads(config)
					if err != nil {
						cli.PrintError("Cannot load configuration file: " + err.Error())
					}
					// report sarif flag
					if c.String("report-sarif") != "" {
						cfg.Reports.Sarif = c.String("report-sarif")
					}
					if c.String("sarif-max-level") != "" {
						cfg.Reports.SarifMaxLevel = c.String("sarif-max-level")
					}

					// Paths from args, then configuration file, then current directory.
					// Always resolved to absolute paths (like analyze/ci/review/baseline)
					// so that file paths reported by rules, and matched against the
					// baseline or exclude patterns, are consistent across commands.
					pathsSlice := []string{}
					for i := 0; i < c.Args().Len(); i++ {
						pathsSlice = append(pathsSlice, c.Args().Get(i))
					}
					if len(pathsSlice) == 0 {
						if len(cfg.SourcesToAnalyzePath) > 0 {
							pathsSlice = cfg.SourcesToAnalyzePath
						} else {
							pathsSlice = []string{"."}
						}
					}
					if err := cfg.SetSourcesToAnalyzePath(pathsSlice); err != nil {
						return err
					}
					// exclude
					if len(cfg.ExcludePatterns) == 0 {
						ex := c.StringSlice("exclude")
						if len(ex) > 0 {
							cfg.SetExcludePatterns(ex)
						}
					}
					// Merge extra file extensions from CLI flags into config
					mergeExtensionFlags(c, cfg)
					// baseline override
					if c.String("baseline") != "" && cfg.Requirements != nil {
						cfg.Requirements.Baseline = c.String("baseline")
					}
					// No report generation here; just lint
					cmd := command.NewLintCommand(cfg, outWriter, runners)
					// pass verbose to command
					cmd.SetVerbose(c.Bool("verbose"))
					command := cmd
					if err := command.Execute(); err != nil {
						return err
					}

					cli.PrintSuccess("No lint violations found.")

					return nil
				},
			},
			{
				Name:  "baseline",
				Usage: "Generate a baseline file to ignore existing lint violations, like PHPStan",
				Flags: []ucli.Flag{
					&ucli.BoolFlag{Name: "verbose", Aliases: []string{"v"}, Usage: "Enable verbose mode", Category: "Global options"},
					&ucli.StringSliceFlag{Name: "exclude", Usage: "Regular expression to exclude files from analysis", Category: "File selection"},
					&ucli.StringFlag{Name: "config", Usage: "Load configuration from file", Category: "Configuration"},
					&ucli.StringFlag{Name: "baseline", Usage: "Path to the baseline file to write (default: .ast-metrics-baseline.yaml, or requirements.baseline from the configuration)", Category: "Configuration"},
					&ucli.StringFlag{Name: "php-extensions", Usage: "Extra file extensions for PHP (comma-separated, e.g. .inc,.module)", Category: "File selection"},
					&ucli.StringFlag{Name: "go-extensions", Usage: "Extra file extensions for Go (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "python-extensions", Usage: "Extra file extensions for Python (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "rust-extensions", Usage: "Extra file extensions for Rust (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "typescript-extensions", Usage: "Extra file extensions for TypeScript (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "java-extensions", Usage: "Extra file extensions for Java (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "csharp-extensions", Usage: "Extra file extensions for C# (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "cpp-extensions", Usage: "Extra file extensions for C++ (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "ruby-extensions", Usage: "Extra file extensions for Ruby (comma-separated)", Category: "File selection"},
				},
				Action: func(ctx context.Context, c *ucli.Command) error {
					if c.Bool("verbose") {
						logrus.SetLevel(logrus.DebugLevel)
					}
					outWriter := bufio.NewWriter(os.Stdout)
					config := configuration.NewConfiguration()
					loader := configuration.NewConfigurationLoader()
					if c.String("config") != "" {
						loader.FilenameToChecks = []string{c.String("config")}
					}
					cfg, err := loader.Loads(config)
					if err != nil {
						cli.PrintError("Cannot load configuration file: " + err.Error())
					}
					// Paths from args, then configuration file, then current directory
					pathsSlice := []string{}
					for i := 0; i < c.Args().Len(); i++ {
						pathsSlice = append(pathsSlice, c.Args().Get(i))
					}
					if len(pathsSlice) == 0 {
						if len(cfg.SourcesToAnalyzePath) > 0 {
							pathsSlice = cfg.SourcesToAnalyzePath
						} else {
							pathsSlice = []string{"."}
						}
					}
					if err := cfg.SetSourcesToAnalyzePath(pathsSlice); err != nil {
						return err
					}
					// exclude
					if len(cfg.ExcludePatterns) == 0 {
						ex := c.StringSlice("exclude")
						if len(ex) > 0 {
							cfg.SetExcludePatterns(ex)
						}
					}
					// Merge extra file extensions from CLI flags into config
					mergeExtensionFlags(c, cfg)

					cmd := command.NewBaselineCommand(cfg, outWriter, runners)
					cmd.Path = c.String("baseline")
					return cmd.Execute()
				},
			},
			{
				Name:  "ci",
				Usage: "Run lint then full analysis with reports (CI mode)",
				Flags: []ucli.Flag{
					&ucli.BoolFlag{Name: "verbose", Aliases: []string{"v"}, Usage: "Enable verbose mode", Category: "Global options"},
					&ucli.BoolFlag{Name: "architecture", Usage: "Read the architecture from the imports and add it to the HTML report. Off in CI unless asked for", Category: "Analysis"},
					&ucli.BoolFlag{Name: "history", Usage: "Tell how the architecture and the numbers of the report got there over the last year. The first run reads a year of commits", Category: "Analysis"},
					&ucli.BoolFlag{Name: "classify", Usage: "Classify the classes by role with the local AI models", Category: "Analysis"},
					&ucli.StringFlag{Name: "architecture-rules", Usage: "Write the architecture as instructions for a team or a coding agent to this file", Category: "Analysis"},
					&ucli.StringSliceFlag{Name: "exclude", Usage: "Regular expression to exclude files from analysis", Category: "File selection"},
					&ucli.StringFlag{Name: "report-html", Usage: "Generate an HTML report", Category: "Report"},
					&ucli.BoolFlag{Name: "open-html", Usage: "Automatically open HTML report in browser", Category: "Report"},
					&ucli.StringFlag{Name: "report-markdown", Usage: "Generate a Markdown report file", Category: "Report"},
					&ucli.StringFlag{Name: "report-json", Usage: "Generate a report in JSON format", Category: "Report"},
					&ucli.BoolFlag{Name: "report-json-functions", Usage: "Add a row per function to each file of the JSON report", Category: "Report"},
					&ucli.StringFlag{Name: "report-openmetrics", Usage: "Generate a report in OpenMetrics format", Category: "Report"},
					&ucli.StringFlag{Name: "report-sarif", Usage: "Generate a report in SARIF format (2.1.0)", Category: "Report"},
					&ucli.BoolFlag{Name: "report-summary", Usage: "Print a summary of the analysis on the standard output. Use --report-summary=false to silence it", Value: true, Category: "Report"},
					&ucli.StringFlag{Name: "config", Usage: "Load configuration from file", Category: "Configuration"},
					&ucli.StringFlag{Name: "compare-with", Aliases: []string{"base"}, Usage: "Compare with another Git branch or commit", Category: "Global options"},
					&ucli.StringFlag{Name: "php-extensions", Usage: "Extra file extensions for PHP (comma-separated, e.g. .inc,.module)", Category: "File selection"},
					&ucli.StringFlag{Name: "go-extensions", Usage: "Extra file extensions for Go (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "python-extensions", Usage: "Extra file extensions for Python (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "rust-extensions", Usage: "Extra file extensions for Rust (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "typescript-extensions", Usage: "Extra file extensions for TypeScript (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "java-extensions", Usage: "Extra file extensions for Java (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "csharp-extensions", Usage: "Extra file extensions for C# (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "cpp-extensions", Usage: "Extra file extensions for C++ (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "ruby-extensions", Usage: "Extra file extensions for Ruby (comma-separated)", Category: "File selection"},
				},
				Action: func(ctx context.Context, c *ucli.Command) error {
					if c.Bool("verbose") {
						logrus.SetLevel(logrus.DebugLevel)
					}
					// Stdout
					outWriter := bufio.NewWriter(os.Stdout)
					// Prepare configuration object
					config := configuration.NewConfiguration()
					// Load configuration file
					loader := configuration.NewConfigurationLoader()
					if c.String("config") != "" {
						loader.FilenameToChecks = []string{c.String("config")}
					}
					cfg, err := loader.Loads(config)
					if err != nil {
						cli.PrintError("Cannot load configuration file: " + err.Error())
					}
					// Paths from args, then configuration file, then current directory.
					// Always resolved to absolute paths so file paths reported by rules
					// (and matched against a baseline or exclude patterns) are consistent
					// with the lint/baseline/review commands.
					pathsSlice := []string{}
					for i := 0; i < c.Args().Len(); i++ {
						pathsSlice = append(pathsSlice, c.Args().Get(i))
					}
					if len(pathsSlice) == 0 {
						if len(cfg.SourcesToAnalyzePath) > 0 {
							pathsSlice = cfg.SourcesToAnalyzePath
						} else {
							pathsSlice = []string{"."}
						}
					}
					if err := cfg.SetSourcesToAnalyzePath(pathsSlice); err != nil {
						return err
					}
					// Exclude patterns
					if len(cfg.ExcludePatterns) == 0 {
						excludePatterns := c.StringSlice("exclude")
						if len(excludePatterns) > 0 {
							cfg.SetExcludePatterns(excludePatterns)
						}
					}
					// Merge extra file extensions from CLI flags into config
					mergeExtensionFlags(c, cfg)

					// A CI run checks the code against its rules: the architecture,
					// its history and the AI classifier all take asking.
					cfg.History = c.Bool("history")
					cfg.Architecture = c.Bool("architecture") || cfg.History
					cfg.ArchitecturePage = cfg.Architecture
					cfg.Classify = c.Bool("classify")
					cfg.ArchitectureRules = c.String("architecture-rules")
					// Reports from flags
					if c.String("report-html") != "" {
						cfg.Reports.Html = c.String("report-html")
					}
					if c.String("report-markdown") != "" {
						cfg.Reports.Markdown = c.String("report-markdown")
					}
					if c.String("report-json") != "" {
						cfg.Reports.Json = c.String("report-json")
					}
					if c.Bool("report-json-functions") {
						cfg.Reports.JsonFunctions = true
					}
					if c.String("report-openmetrics") != "" {
						cfg.Reports.OpenMetrics = c.String("report-openmetrics")
					}
					if c.String("report-sarif") != "" {
						cfg.Reports.Sarif = c.String("report-sarif")
					}
					if c.Bool("open-html") {
						cfg.Reports.OpenHtml = true
					}
					if c.IsSet("report-summary") {
						wantsSummary := c.Bool("report-summary")
						cfg.Reports.Summary = &wantsSummary
					}
					// CI defaults for reports if not set
					if cfg.Reports.Html == "" {
						cfg.Reports.Html = "ast-metrics-html-report"
					}
					if cfg.Reports.Markdown == "" {
						cfg.Reports.Markdown = "ast-metrics-markdown-report.md"
					}
					if cfg.Reports.Json == "" {
						cfg.Reports.Json = "ast-metrics-report.json"
					}
					if cfg.Reports.OpenMetrics == "" {
						cfg.Reports.OpenMetrics = "metrics.txt"
					}
					if cfg.Reports.Sarif == "" {
						cfg.Reports.Sarif = "ast-metrics-report.sarif"
					}
					// Compare with
					if c.String("compare-with") != "" {
						cfg.CompareWith = c.String("compare-with")
					}
					// Run CI command
					cmd := command.NewCICommand(cfg, outWriter, runners)
					if err := cmd.Execute(); err != nil {
						return err
					}
					return nil
				},
			},
			{
				Name:      "review",
				Usage:     "Find new or worsened issues in your changes",
				ArgsUsage: "[path...]",
				Description: `Review your branch and local edits against the point where you branched off.
Use --base HEAD to review only uncommitted changes. Without paths, review
uses the configured sources or the current directory.

Examples
  ast-metrics review --base HEAD
  ast-metrics review --base main src/
  ast-metrics review -o changes.html
  ast-metrics review --fail-on high --report-markdown review.md

By default, findings do not fail the command. With --fail-on high, medium
or any, incomplete analysis also returns a nonzero exit code.`,
				Flags: []ucli.Flag{
					&ucli.BoolFlag{Name: "verbose", Aliases: []string{"v"}, Usage: "Enable verbose mode", Category: "Global options"},
					&ucli.StringFlag{Name: "base", Usage: "Git branch or commit to compare against (default: origin/main, origin/master, main or master)", Category: "Review"},
					&ucli.StringFlag{Name: "format", Usage: "Output format: text, markdown or json", Value: "text", Category: "Review"},
					&ucli.StringFlag{Name: "fail-on", Usage: "Exit with an error at this severity or higher (high, medium, any or never)", Value: "never", Category: "Review"},
					&ucli.StringFlag{Name: "output", Aliases: []string{"o"}, Usage: "Save to a .html, .md, .json, .sarif or .txt file. The HTML page compares the architecture and the functions", Category: "Report"},
					&ucli.IntFlag{Name: "limit", Aliases: []string{"max-findings"}, Usage: "Regressions to show in text and Markdown (0 for all)", Value: 5, Category: "Review"},
					&ucli.StringFlag{Name: "report-markdown", Usage: "Write the Markdown report to the given file", Category: "Report"},
					&ucli.StringFlag{Name: "report-json", Usage: "Write the full JSON report to the given file", Category: "Report"},
					&ucli.StringFlag{Name: "report-sarif", Usage: "Write regressions as SARIF 2.1.0 to the given file", Category: "Report"},
					&ucli.StringFlag{Name: "sarif-max-level", Usage: "Highest SARIF level (error, warning or note). GitHub checks this separately from --fail-on", Category: "Report"},
					&ucli.StringSliceFlag{Name: "exclude", Usage: "Regular expression to exclude files from analysis", Category: "File selection"},
					&ucli.StringFlag{Name: "config", Usage: "Load configuration from file", Category: "Configuration"},
					&ucli.StringFlag{Name: "php-extensions", Usage: "Extra file extensions for PHP (comma-separated, e.g. .inc,.module)", Category: "File selection"},
					&ucli.StringFlag{Name: "go-extensions", Usage: "Extra file extensions for Go (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "python-extensions", Usage: "Extra file extensions for Python (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "rust-extensions", Usage: "Extra file extensions for Rust (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "typescript-extensions", Usage: "Extra file extensions for TypeScript (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "java-extensions", Usage: "Extra file extensions for Java (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "csharp-extensions", Usage: "Extra file extensions for C# (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "cpp-extensions", Usage: "Extra file extensions for C++ (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "ruby-extensions", Usage: "Extra file extensions for Ruby (comma-separated)", Category: "File selection"},
				},
				Action: func(ctx context.Context, c *ucli.Command) error {
					if c.Bool("verbose") {
						logrus.SetLevel(logrus.DebugLevel)
					}
					config := configuration.NewConfiguration()
					loader := configuration.NewConfigurationLoader()
					if c.String("config") != "" {
						loader.FilenameToChecks = []string{c.String("config")}
					}
					cfg, err := loader.Loads(config)
					if err != nil {
						return fmt.Errorf("cannot load configuration: %w", err)
					}
					if path := c.String("config"); path != "" && !cfg.IsComingFromConfigFile {
						return fmt.Errorf("cannot open configuration %q. Check the path passed to --config", path)
					}
					// Paths from args, then configuration file, then current directory
					pathsSlice := []string{}
					for i := 0; i < c.Args().Len(); i++ {
						pathsSlice = append(pathsSlice, c.Args().Get(i))
					}
					if len(pathsSlice) == 0 {
						if len(cfg.SourcesToAnalyzePath) > 0 {
							pathsSlice = cfg.SourcesToAnalyzePath
						} else {
							pathsSlice = []string{"."}
						}
					}
					if err := cfg.SetSourcesToAnalyzePath(pathsSlice); err != nil {
						return err
					}
					// Exclude patterns
					if len(cfg.ExcludePatterns) == 0 {
						if ex := c.StringSlice("exclude"); len(ex) > 0 {
							cfg.SetExcludePatterns(ex)
						}
					}
					mergeExtensionFlags(c, cfg)

					cmd := command.NewReviewCommand(cfg, os.Stdout, runners)
					cmd.BaseRef = c.String("base")
					cmd.Format = c.String("format")
					cmd.FailOn = c.String("fail-on")
					cmd.MaxFindings = c.Int("limit")
					cmd.Output = c.String("output")
					cmd.ReportMarkdown = c.String("report-markdown")
					cmd.ReportJson = c.String("report-json")
					cmd.ReportSarif = c.String("report-sarif")
					cmd.ReportSarifMaxLevel = c.String("sarif-max-level")
					return cmd.Execute()
				},
			},
			{
				Name:    "architecture",
				Aliases: []string{"arch"},
				Usage:   "Explore dependencies, export a map or compare revisions",
				Description: `Show the current architecture or compare it with a Git revision.
Use --output to save a file. Its extension selects the format.

Examples
  ast-metrics arch --output architecture.svg
  ast-metrics arch --output map.mmd
  ast-metrics arch --output explore.html
  ast-metrics arch --since main -o changes.md
  ast-metrics arch --since main -o changes.html
  ast-metrics arch --since main --strict`,
				ArgsUsage: "[path]",
				Flags: []ucli.Flag{
					&ucli.BoolFlag{Name: "trace", Usage: "Replay each first-parent commit between --since and --to to locate component and link changes", Category: "Architecture"},
					&ucli.StringFlag{Name: "to", Usage: "Compare --since with this commit instead of local files", Category: "Architecture"},
					&ucli.StringFlag{Name: "since", Aliases: []string{"base"}, Usage: "Compare with a Git revision. Use -o changes.html to explore architecture, complexity and files often edited together", Category: "Architecture"},
					&ucli.BoolFlag{Name: "strict", Usage: "Fail if --since finds a new cycle or a dependency against the layers", Category: "Architecture"},
					&ucli.StringFlag{Name: "format", Usage: "Choose text, json, svg, mermaid, html or markdown (with --since)", Category: "Architecture"},
					&ucli.StringFlag{Name: "output", Aliases: []string{"o"}, Usage: "Save to a .svg, .mmd, .html, .md, .json or .txt file", Category: "Architecture"},
				},
				Action: func(ctx context.Context, c *ucli.Command) error {
					if c.Args().Len() > 1 {
						return fmt.Errorf("choose one project path, for example ast-metrics arch .")
					}
					path := "."
					if c.Args().Len() > 0 {
						path = c.Args().First()
					}
					cmd := command.NewArchitectureCommand(path, os.Stdout)
					cmd.Trace = c.Bool("trace")
					cmd.To = c.String("to")
					cmd.Since, cmd.Strict, cmd.Format = c.String("since"), c.Bool("strict"), c.String("format")
					cmd.Output = c.String("output")
					err := cmd.Execute()
					if err == command.ErrArchitectureBroke {
						return ucli.Exit("", 1)
					}
					return err
				},
			},
			{
				Name:  "plan",
				Usage: "Choose where to refactor first and see why",
				Description: `Rank functions and imports involved in cycles. Effort estimates are relative.
Run from the project root. Pass a directory to rank only the files below it.
Files excluded in your configuration are left out.

Examples
  ast-metrics plan
  ast-metrics plan src/billing
  ast-metrics plan --limit 5 -o plan.md
  ast-metrics plan --format json`,
				ArgsUsage: "[directory]",
				Flags: []ucli.Flag{
					&ucli.IntFlag{Name: "limit", Value: 3, Usage: "Maximum number of suggestions"},
					&ucli.StringFlag{Name: "format", Usage: "Output format: text, markdown or json"},
					&ucli.StringFlag{Name: "output", Aliases: []string{"o"}, Usage: "Save to a .txt, .md or .json file"},
					&ucli.BoolFlag{Name: "explain", Usage: "Show how priorities are computed"},
				},
				Action: func(ctx context.Context, c *ucli.Command) error {
					if c.Args().Len() > 1 {
						return fmt.Errorf("choose one project directory")
					}
					root := c.Args().First()
					if root == "" {
						root = "."
					}
					return (command.PlanCommand{Root: root, Limit: c.Int("limit"), Format: c.String("format"), Output: c.String("output"), Explain: c.Bool("explain")}).Execute(os.Stdout)
				},
			},
			{
				Name:  "impact",
				Usage: "Find files and tests that may be affected by a change",
				Description: `With no arguments, check staged, unstaged and untracked files against HEAD.
Pass files or directories to explore a change before you make it. Tests are never run.
For Go and TypeScript, see which exported declarations changed.
Pass a file to list its declarations, or use --tests-only to skip this check.

Examples
  ast-metrics impact
  ast-metrics impact --base main --tests-only
  ast-metrics impact --explain src/store.go
  ast-metrics impact src/billing
  ast-metrics impact --max-depth 1 --format json src/store.go`,
				ArgsUsage: "[file or directory...]",
				Flags: []ucli.Flag{
					&ucli.StringFlag{Name: "root", Value: ".", Usage: "Resolve file paths from this directory"},
					&ucli.StringFlag{Name: "base", Usage: "Include changes since the branch split from this Git revision (default HEAD)"},
					&ucli.StringFlag{Name: "format", Value: "text", Usage: "Output format: text or json"},
					&ucli.BoolFlag{Name: "tests-only", Usage: "Show suggested tests without listing other dependents (text only)"},
					&ucli.BoolFlag{Name: "explain", Usage: "Show how each file depends on the change (always included in JSON)"},
					&ucli.IntFlag{Name: "max-depth", Usage: "Follow dependencies up to this many steps (1 for direct only, 0 for all)"},
					&ucli.IntFlag{Name: "limit", Value: 10, Usage: "Show this many items per section in text output (0 for all)"},
				},
				Action: func(ctx context.Context, c *ucli.Command) error {
					cmd := command.ImpactCommand{
						Explain: c.Bool("explain"), TestsOnly: c.Bool("tests-only"),
						Root: c.String("root"), Files: c.Args().Slice(), Base: c.String("base"),
						Format: c.String("format"), MaxDepth: c.Int("max-depth"), Limit: c.Int("limit"),
					}
					return cmd.Execute(os.Stdout)
				},
			},
			{
				Name:      "who-uses",
				Usage:     "List the files that depend on a library, directly or through other files, and the communities they belong to",
				ArgsUsage: "<library> [path...]",
				Flags: []ucli.Flag{
					&ucli.BoolFlag{Name: "verbose", Aliases: []string{"v"}, Usage: "Enable verbose mode", Category: "Global options"},
					&ucli.StringFlag{Name: "format", Usage: "Output format: text or json", Value: "text", Category: "Who uses"},
					&ucli.IntFlag{Name: "max-depth", Usage: "How many levels past the importing files to follow (0: no limit)", Value: 0, Category: "Who uses"},
					&ucli.IntFlag{Name: "limit", Usage: "Maximum number of files listed per level in the text output (0: all)", Value: 20, Category: "Who uses"},
					&ucli.StringSliceFlag{Name: "exclude", Usage: "Regular expression to exclude files from analysis", Category: "File selection"},
					&ucli.StringFlag{Name: "config", Usage: "Load configuration from file", Category: "Configuration"},
					&ucli.StringFlag{Name: "php-extensions", Usage: "Extra file extensions for PHP (comma-separated, e.g. .inc,.module)", Category: "File selection"},
					&ucli.StringFlag{Name: "go-extensions", Usage: "Extra file extensions for Go (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "python-extensions", Usage: "Extra file extensions for Python (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "rust-extensions", Usage: "Extra file extensions for Rust (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "typescript-extensions", Usage: "Extra file extensions for TypeScript (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "java-extensions", Usage: "Extra file extensions for Java (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "csharp-extensions", Usage: "Extra file extensions for C# (comma-separated)", Category: "File selection"},
				},
				Action: func(ctx context.Context, c *ucli.Command) error {
					if c.Bool("verbose") {
						logrus.SetLevel(logrus.DebugLevel)
					}
					if c.Args().Len() == 0 {
						return fmt.Errorf("please name the library to look for, e.g. ast-metrics who-uses log4j")
					}
					config := configuration.NewConfiguration()
					loader := configuration.NewConfigurationLoader()
					if c.String("config") != "" {
						loader.FilenameToChecks = []string{c.String("config")}
					}
					cfg, err := loader.Loads(config)
					if err != nil {
						cli.PrintError("Cannot load configuration file: " + err.Error())
					}
					// The library first, then the paths: from args, then the
					// configuration file, then the current directory
					pathsSlice := c.Args().Slice()[1:]
					if len(pathsSlice) == 0 {
						if len(cfg.SourcesToAnalyzePath) > 0 {
							pathsSlice = cfg.SourcesToAnalyzePath
						} else {
							pathsSlice = []string{"."}
						}
					}
					if err := cfg.SetSourcesToAnalyzePath(pathsSlice); err != nil {
						return err
					}
					if len(cfg.ExcludePatterns) == 0 {
						if ex := c.StringSlice("exclude"); len(ex) > 0 {
							cfg.SetExcludePatterns(ex)
						}
					}
					mergeExtensionFlags(c, cfg)

					cmd := command.NewWhoUsesCommand(cfg, os.Stdout, runners, c.Args().First())
					cmd.Format = c.String("format")
					cmd.MaxDepth = c.Int("max-depth")
					cmd.Limit = c.Int("limit")
					return cmd.Execute()
				},
			},
			{
				Name:  "deploy:github",
				Usage: "Deploy AST-Metrics workflow to all repositories in a GitHub organization. It open a PR for each repository.",
				Flags: []ucli.Flag{
					&ucli.StringFlag{
						Name:     "token",
						Usage:    "GitHub personal access token (required)",
						Required: true,
					},
					&ucli.StringFlag{
						Name:  "branch",
						Usage: "Branch name to create (default: chore/ast-metrics-setup)",
						Value: "chore/ast-metrics-setup",
					},
					&ucli.StringFlag{
						Name:  "workflow-path",
						Usage: "Path to the workflow file (default: .github/workflows/ast-metrics.yml)",
						Value: ".github/workflows/ast-metrics.yml",
					},
					&ucli.BoolFlag{
						Name:  "include-forks",
						Usage: "Include forked repositories",
						Value: false,
					},
				},
				Action: func(ctx context.Context, c *ucli.Command) error {
					if c.Args().Len() == 0 {
						return fmt.Errorf("usage: ast-metrics deploy:github --token <token> <org>")
					}
					org := c.Args().First()
					token := c.String("token")
					branch := c.String("branch")
					workflowPath := c.String("workflow-path")
					includeForks := c.Bool("include-forks")

					cmd := command.NewDeployGithubOrganizationCommand(org, token, branch, workflowPath, includeForks)
					err := cmd.Execute()
					if err != nil {
						return err
					}
					return nil
				},
			},
			{
				Name:    "init",
				Aliases: []string{"i"},
				Usage:   "Create a default configuration file",
				Action: func(ctx context.Context, c *ucli.Command) error {
					// Run command
					command := command.NewInitConfigurationCommand()
					err := command.Execute()
					if err != nil {
						return err
					}
					return nil
				},
			},
			{
				Name:  "mcp",
				Usage: "Start MCP (Model Context Protocol) server for AI coding agents (stdio transport)",
				Flags: []ucli.Flag{
					&ucli.StringSliceFlag{
						Name:     "exclude",
						Usage:    "Regular expression to exclude files from analysis",
						Category: "File selection",
					},
					&ucli.StringFlag{
						Name:     "config",
						Usage:    "Load configuration from file",
						Category: "Configuration",
					},
					&ucli.StringFlag{Name: "php-extensions", Usage: "Extra file extensions for PHP (comma-separated, e.g. .inc,.module)", Category: "File selection"},
					&ucli.StringFlag{Name: "go-extensions", Usage: "Extra file extensions for Go (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "python-extensions", Usage: "Extra file extensions for Python (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "rust-extensions", Usage: "Extra file extensions for Rust (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "java-extensions", Usage: "Extra file extensions for Java (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "csharp-extensions", Usage: "Extra file extensions for C# (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "cpp-extensions", Usage: "Extra file extensions for C++ (comma-separated)", Category: "File selection"},
					&ucli.StringFlag{Name: "ruby-extensions", Usage: "Extra file extensions for Ruby (comma-separated)", Category: "File selection"},
				},
				Action: func(ctx context.Context, c *ucli.Command) error {
					// Redirect all logging to stderr (stdout is reserved for JSON-RPC)
					logrus.SetOutput(os.Stderr)
					logrus.SetLevel(logrus.WarnLevel)

					// Disable pterm output (would corrupt JSON-RPC on stdout)
					pterm.DisableColor()
					pterm.DisableOutput()

					// Prepare configuration
					config := configuration.NewConfiguration()
					loader := configuration.NewConfigurationLoader()
					if c.String("config") != "" {
						loader.FilenameToChecks = []string{c.String("config")}
					}
					config, err := loader.Loads(config)
					if err != nil {
						logrus.Warn("Cannot load configuration file: " + err.Error())
					}

					// Paths from args
					paths := c.Args()
					if paths.Len() > 0 {
						pathsSlice := make([]string, paths.Len())
						for i := 0; i < paths.Len(); i++ {
							pathsSlice[i] = paths.Get(i)
						}
						if err := config.SetSourcesToAnalyzePath(pathsSlice); err != nil {
							return err
						}
					}

					// Exclude patterns
					if len(config.ExcludePatterns) == 0 {
						excludePatterns := c.StringSlice("exclude")
						if len(excludePatterns) > 0 {
							config.SetExcludePatterns(excludePatterns)
						}
					}

					// Merge extra file extensions from CLI flags into config
					mergeExtensionFlags(c, config)

					// Create and start MCP server
					s := mcpserver.NewMCPServer(version, config, runners)
					return mcpserver.ServeStdio(s)
				},
			},
		},
	}
}

func mergeExtensionFlags(c *ucli.Command, config *configuration.Configuration) {
	for _, pair := range []struct{ flag, lang string }{
		{"php-extensions", "php"}, {"go-extensions", "go"},
		{"python-extensions", "python"}, {"rust-extensions", "rust"},
		{"typescript-extensions", "typescript"},
		{"java-extensions", "java"}, {"csharp-extensions", "csharp"},
		{"cpp-extensions", "cpp"},
		{"ruby-extensions", "ruby"},
	} {
		if v := c.String(pair.flag); v != "" {
			if config.Extensions == nil {
				config.Extensions = map[string][]string{}
			}
			for _, ext := range strings.Split(v, ",") {
				ext = strings.TrimSpace(ext)
				if ext != "" {
					config.Extensions[pair.lang] = append(config.Extensions[pair.lang], ext)
				}
			}
		}
	}
}
