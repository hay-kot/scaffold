package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"charm.land/glamour/v2"
	"github.com/hay-kot/scaffold/app/commands"
	"github.com/hay-kot/scaffold/app/core/engine"
	"github.com/hay-kot/scaffold/app/scaffold/scaffoldrc"
	"github.com/hay-kot/scaffold/internal/appdirs"
	"github.com/hay-kot/scaffold/internal/printer"
	"github.com/hay-kot/scaffold/internal/styles"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v3"
)

var (
	// Build information. Populated at build-time via -ldflags flag.
	version = "dev"
	commit  = "HEAD"
	date    = "now"
)

var ErrLinterErrors = errors.New("scaffold errors found")

func build() string {
	short := commit
	if len(commit) > 7 {
		short = commit[:7]
	}

	return fmt.Sprintf("%s (%s) %s", version, short, date)
}

func main() {
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr}).Level(zerolog.WarnLevel)

	ctrl := &commands.Controller{
		Version: version,
	}
	console := printer.New(os.Stdout)

	app := &cli.Command{
		Name:    "scaffold",
		Usage:   "scaffold projects and files from your terminal",
		Version: build(),
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "scaffoldrc",
				Usage:   "path to scaffoldrc file",
				Value:   appdirs.RCFilepath(),
				Sources: cli.EnvVars("SCAFFOLDRC"),
			},
			&cli.StringSliceFlag{
				Name:    "scaffold-dir",
				Usage:   "paths to directories containing scaffold templates",
				Value:   []string{"./.scaffold"},
				Sources: cli.EnvVars("SCAFFOLD_DIR"),
			},
			&cli.StringSliceFlag{
				Name:    "snippet-dir",
				Usage:   "extra snippet locations (directory, file, or glob), searched after the scaffoldrc snippets",
				Sources: cli.EnvVars("SCAFFOLD_SNIPPET_DIR"),
			},
			&cli.StringFlag{
				Name:    "cache",
				Usage:   "path to the local scaffold directory default",
				Value:   appdirs.CacheDir(),
				Sources: cli.EnvVars("SCAFFOLD_CACHE"),
			},
			&cli.StringFlag{
				Name:    "log-level",
				Usage:   "log level (debug, info, warn, error, fatal, panic)",
				Value:   "warn",
				Sources: cli.EnvVars("SCAFFOLD_LOG_LEVEL", "SCAFFOLD_SETTINGS_LOG_LEVEL"),
			},
			&cli.StringFlag{
				Name:    "log-file",
				Usage:   "log file to write to (use 'stdout' for stdout)",
				Sources: cli.EnvVars("SCAFFOLD_SETTINGS_LOG_FILE"),
			},
			&cli.StringFlag{
				Name:    "theme",
				Usage:   "theme to use for the scaffold output",
				Value:   "scaffold",
				Sources: cli.EnvVars("SCAFFOLD_SETTINGS_THEME", "SCAFFOLD_THEME"),
			},
			&cli.StringFlag{
				Name:    "run-hooks",
				Usage:   "run hooks (never, always, prompt) when provided overrides scaffold rc",
				Sources: cli.EnvVars("SCAFFOLD_SETTINGS_RUN_HOOKS"),
			},
		},
		Before: func(ctx context.Context, c *cli.Command) (context.Context, error) {
			ctrl.Flags = commands.Flags{
				Cache:          c.String("cache"),
				ScaffoldRCPath: c.String("scaffoldrc"),
				ScaffoldDirs:   c.StringSlice("scaffold-dir"),
				SnippetDirs:    c.StringSlice("snippet-dir"),
			}

			dir := filepath.Dir(ctrl.Flags.ScaffoldRCPath)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return ctx, fmt.Errorf("failed to create scaffoldrc directory: %w", err)
			}

			if _, err := os.Stat(ctrl.Flags.ScaffoldRCPath); os.IsNotExist(err) {
				if err := os.WriteFile(ctrl.Flags.ScaffoldRCPath, []byte{}, 0o644); err != nil {
					return ctx, fmt.Errorf("failed to create scaffoldrc file: %w", err)
				}
			}

			if err := os.MkdirAll(c.String("cache"), 0o755); err != nil {
				return ctx, fmt.Errorf("failed to create cache directory: %w", err)
			}

			// Parse scaffoldrc file
			scaffoldrcFile, err := os.Open(ctrl.Flags.ScaffoldRCPath)
			if err != nil {
				if !errors.Is(err, os.ErrNotExist) {
					return ctx, fmt.Errorf("failed to open scaffoldrc file: %w", err)
				}
				log.Debug().Msg("scaffoldrc file does not exist, skipping")
			}

			rc := scaffoldrc.Default()

			if scaffoldrcFile != nil {
				rc, err = scaffoldrc.New(scaffoldrcFile)
				if err != nil {
					return ctx, err
				}
			}

			//
			// Override Settings with Flags
			//
			if c.IsSet("theme") {
				rc.Settings.Theme = styles.HuhTheme(c.String("theme"))
			}

			if c.IsSet("run-hooks") {
				rc.Settings.RunHooks = scaffoldrc.ParseRunHooksOption(c.String("run-hooks"))
			}

			if c.IsSet("log-level") {
				level, err := zerolog.ParseLevel(c.String("log-level"))
				if err != nil {
					return ctx, fmt.Errorf("failed to parse log level: %w", err)
				}

				log.Logger = log.Level(level)
			}

			if c.IsSet("log-file") {
				rc.Settings.LogFile = c.String("log-file")

				if !strings.HasPrefix(rc.Settings.LogFile, "/") {
					// If the file path is not absolute, we want to make it absolute
					// so that it is relative to the cwd and not the scaffoldrc file.
					absLogFilePath, err := filepath.Abs(rc.Settings.LogFile)
					if err != nil {
						return ctx, err
					}

					rc.Settings.LogFile = absLogFilePath
				}
			}

			//
			// Validate Runtime Config
			//
			err = rc.Validate()
			if err != nil {
				scaferrs := scaffoldrc.RcValidationErrors{}
				switch {
				case errors.As(err, &scaferrs):
					errlist := make([]printer.KeyValueError, 0, len(scaferrs))
					for _, err := range scaferrs {
						errlist = append(errlist, printer.KeyValueError{Key: err.Key, Message: err.Cause.Error()})
					}

					console.KeyValueValidationError("ScaffoldRC Errors", errlist)
				default:
					return ctx, fmt.Errorf("unexpected error return from validator: %w", err)
				}
			}

			if rc.Settings.LogFile != "stdout" {
				logpath := rc.Settings.LogFile
				if !strings.HasPrefix(ctrl.Flags.ScaffoldRCPath, "/") {
					// Assume that the path is relative to the scaffold rc file
					logpath = filepath.Join(dir, rc.Settings.LogFile)
				}

				f, err := os.OpenFile(logpath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
				if err != nil {
					return ctx, fmt.Errorf("failed to open log file: %w", err)
				}

				log.Logger = log.Output(zerolog.ConsoleWriter{
					Out:     f,
					NoColor: true,
				})
			}

			styles.SetGlobalStyles(rc.Settings.Theme)
			console = console.WithBase(styles.Base).WithLight(styles.Light)

			ctrl.Prepare(engine.New(engine.WithLogger(slog.New(zerolog.NewSlogHandler(log.Logger)))), rc)
			return ctx, nil
		},
		Commands: []*cli.Command{
			{
				Name:      "new",
				Usage:     "create a new project from a scaffold",
				UsageText: "scaffold new [flags] [scaffold (url | path)] [variables...]",
				Description: `Create a new project from a scaffold template.

Pass variables via CLI using key[:type]=value format:
  • key=value           - string (default)
  • key:int=123         - integer
  • key:bool=true       - boolean
  • key:[]string=a,b,c  - array (escape commas: a\,b)
  • key:json={...}      - JSON object

Examples:
  scaffold new github.com/hay-kot/scaffold-go-cli
  scaffold new mytemplate Project=MyApp Port:int=8080
  scaffold new --preset dev mytemplate Project=MyApp Features:[]string=auth,api

Note: CLI variables override preset values.`,
				Flags: []cli.Flag{
					&cli.BoolFlag{
						Name:  "no-prompt",
						Usage: "disable interactive mode (use with --preset and/or CLI variables)",
						Value: false,
					},
					&cli.StringFlag{
						Name:  "preset",
						Usage: "preset to use for the scaffold",
						Value: "",
					},
					&cli.StringFlag{
						Name:  "snapshot",
						Usage: "path or `stdout` to save the output ast",
						Value: "",
					},
					&cli.BoolFlag{
						Name:    "overwrite",
						Usage:   "overwrite existing files",
						Sources: cli.EnvVars("SCAFFOLD_OVERWRITE"),
					},
					&cli.BoolFlag{
						Name:    "force",
						Usage:   "allow scaffolding when git working tree is dirty",
						Value:   true,
						Sources: cli.EnvVars("SCAFFOLD_FORCE"),
					},
					&cli.StringFlag{
						Name:    "output-dir",
						Usage:   "scaffold output directory (use ':memory:' for in-memory filesystem)",
						Value:   ".",
						Sources: cli.EnvVars("SCAFFOLD_OUT"),
					},
					&cli.BoolFlag{
						Name:  "dry-run",
						Usage: "validate and show what files would be created without writing (outputs JSON)",
						Value: false,
					},
				},
				Action: func(ctx context.Context, c *cli.Command) error {
					return ctrl.New(c.Args().Slice(), commands.FlagsNew{
						NoPrompt:   c.Bool("no-prompt"),
						Preset:     c.String("preset"),
						Snapshot:   c.String("snapshot"),
						Overwrite:  c.Bool("overwrite"),
						ForceApply: c.Bool("force"),
						OutputDir:  c.String("output-dir"),
						DryRun:     c.Bool("dry-run"),
					})
				},
			},
			{
				Name: "list",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:  "cwd",
						Usage: "current working directory to list scaffolds for",
						Value: ".",
					},
					&cli.BoolFlag{
						Name:  "json",
						Usage: "output in JSON format for programmatic use",
						Value: false,
					},
				},
				Aliases: []string{"ls"},
				Usage:   "list available scaffolds",
				Action: func(ctx context.Context, c *cli.Command) error {
					return ctrl.List(commands.FlagsList{
						OutputDir: c.String("cwd"),
						JSON:      c.Bool("json"),
					})
				},
			},
			{
				Name:   "update",
				Usage:  "update the local cache of scaffolds",
				Action: ctrl.Update,
			},
			{
				Name:      "inspect",
				Usage:     "inspect a scaffold and output its structure as JSON",
				UsageText: "scaffold inspect [scaffold (url | path)]",
				Description: `Inspect a scaffold and output its structure as JSON.

This command is useful for programmatic access to scaffold metadata,
including questions, presets, computed values, and features.

Examples:
  scaffold inspect mytemplate
  scaffold inspect github.com/hay-kot/scaffold-go-cli
  scaffold inspect ./path/to/scaffold`,
				Action: func(ctx context.Context, c *cli.Command) error {
					path := c.Args().First()
					if path == "" {
						return errors.New("scaffold path is required")
					}

					return ctrl.Inspect(commands.FlagsInspect{
						Path: path,
					})
				},
			},
			{
				Name:      "lint",
				Usage:     "lint a scaffoldrc file",
				UsageText: "scaffold lint [scaffold file]",
				Action: func(ctx context.Context, c *cli.Command) error {
					pfpath := c.Args().First()
					if pfpath == "" {
						return errors.New("no file provided")
					}

					err := ctrl.Lint(pfpath)
					if err != nil {
						errlist, ok := err.(commands.ErrList) // nolint: errorlint
						if !ok {
							return err
						}

						items := make([]printer.StatusListItem, 0, len(errlist))
						for _, e := range errlist {
							items = append(items, printer.StatusListItem{Ok: false, Status: e.Error()})
						}

						console.StatusList("Scaffold Errors", items)

						return ErrLinterErrors
					}

					return nil
				},
			},
			{
				Name:  "init",
				Usage: "initialize a new scaffold in the current directory for template scaffolds",
				Flags: []cli.Flag{
					&cli.BoolFlag{
						Name:  "stealth",
						Usage: "add .scaffold to .git/info/exclude (user-local, not committed)",
						Value: false,
					},
				},
				Action: ctrl.Init,
			},
			{
				Name:  "schema",
				Usage: "output JSON schema for scaffold configuration files",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:  "type",
						Usage: "schema type: 'scaffold' for scaffold.yaml or 'scaffoldrc' for scaffoldrc.yml",
						Value: "scaffold",
					},
				},
				Action: ctrl.Schema,
			},
			{
				Name:      "snip",
				Usage:     "render a single file snippet",
				UsageText: "scaffold snip [flags] [snippet] [variables...]",
				Description: `Render a single file snippet into the current directory.

A snippet is a template file with optional YAML front matter that uses the
scaffold.yaml schema (questions, computed, messages, presets). Snippets are
found in the scaffoldrc 'snippets' locations, or in a 'snippets' directory
next to the scaffoldrc file when none are configured.

The snippet is written to ./<snippet file name> and never replaces an
existing file unless --overwrite is set. Use --output to choose another path
or directory, and '--output -' to write to stdout.

Examples:
  scaffold snip
  scaffold snip taskfile
  scaffold snip readme.md description="My project"
  scaffold snip --output - gitignore > .gitignore`,
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:    "output",
						Aliases: []string{"o"},
						Usage:   "file or directory to write to, or '-' for stdout (default: current directory)",
					},
					&cli.BoolFlag{
						Name:    "overwrite",
						Usage:   "overwrite an existing file",
						Sources: cli.EnvVars("SCAFFOLD_OVERWRITE"),
					},
					&cli.BoolFlag{
						Name:  "no-prompt",
						Usage: "disable interactive mode (use with --preset and/or CLI variables)",
					},
					&cli.StringFlag{
						Name:  "preset",
						Usage: "preset to use with --no-prompt",
					},
					&cli.BoolFlag{
						Name:    "list",
						Aliases: []string{"l"},
						Usage:   "list available snippets",
					},
				},
				Action: func(ctx context.Context, c *cli.Command) error {
					return ctrl.Snip(c.Args().Slice(), commands.FlagsSnip{
						Output:    c.String("output"),
						Overwrite: c.Bool("overwrite"),
						NoPrompt:  c.Bool("no-prompt"),
						Preset:    c.String("preset"),
						List:      c.Bool("list"),
					})
				},
			},
			{
				Name:   "dev",
				Hidden: true,
				Usage:  "development commands for testing",
				Commands: []*cli.Command{
					{
						Name:  "printer",
						Usage: "demos the printer",
						Action: func(ctx context.Context, c *cli.Command) error {
							console.Title(" --- Unknown Error ---")
							console.LineBreak()

							console.FatalError(errors.New("this is a basic error's message"))

							console.LineBreak()
							console.Title(" --- List ---")
							console.LineBreak()

							console.List("List Items", []string{"item 1", "item 2", "item 3"})

							console.LineBreak()
							console.Title(" --- StatusList ---")
							console.LineBreak()

							console.StatusList("Status Items", []printer.StatusListItem{
								{Ok: true, Status: "Status 1"},
								{Ok: false, Status: "Status 2"},
								{Ok: true, Status: "Status 3"},
							})

							console.LineBreak()
							console.Title(" --- Key Value Error ---")
							console.LineBreak()

							console.KeyValueValidationError("Key Value Errors", []printer.KeyValueError{
								{Key: "alias.gh", Message: "invalid choice for key_1"},
								{Key: "settings.theme", Message: "invalid theme 'x-theme'"},
							})

							return nil
						},
					},
					{
						Name: "dump",
						Action: func(ctx context.Context, c *cli.Command) error {
							rcyml, err := ctrl.RuntimeConfigYAML()
							if err != nil {
								return err
							}

							rcmd := "# Scaffold RC\n\n ```yaml\n" + rcyml + "\n```"

							s, err := glamour.RenderWithEnvironmentConfig(rcmd)
							if err != nil {
								return err
							}

							fmt.Print(s)
							return nil
						},
					},
					{
						Name: "migrate",
						Action: func(ctx context.Context, c *cli.Command) error {
							err := appdirs.MigrateLegacyPaths()
							if err != nil {
								return err
							}

							log.Info().Msg("migrated legacy paths")
							return nil
						},
					},
				},
			},
		},
	}

	if err := app.Run(context.Background(), os.Args); err != nil {
		errstr := err.Error()

		switch {
		// ignore these errors, urfave/cli does not provide any way to hanldle them
		// without direct string comparison :(
		case strings.HasPrefix(errstr, "flag provided but not defined"), errors.Is(err, ErrLinterErrors):
			// ignore
		default:
			console.FatalError(err)
		}

		os.Exit(1)
	}
}
