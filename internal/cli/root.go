package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/petergi/ebook-mechanic-cli/internal/report"
)

var errUnsuccessful = errors.New("one or more books failed")

// RootFlags contains global flags shared across all commands
type RootFlags struct {
	Format      string
	Output      string
	Verbose     bool
	Color       bool
	MinSeverity string
	Severities  []string
	MaxErrors   int
}

func buildVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

// NewRootCmd creates the root command for the CLI
func NewRootCmd() *cobra.Command {
	flags := &RootFlags{}

	cmd := &cobra.Command{
		Use:     "ebm",
		Version: buildVersion(),
		Short:   "Validate and repair EPUB and PDF files",
		Long: `ebm - Ebook Mechanic CLI

Validate and repair EPUB and PDF files with comprehensive reporting.

  - Run without arguments to launch the interactive TUI.
  - Run with a file or directory path to quick-validate (e.g. 'ebm mybook.epub').
  - Use subcommands ('repair', 'batch') for specific operations.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		Example: `  # Interactive TUI mode
  ebm

  # CLI validation
  ebm validate book.epub
  ebm validate book.epub --format json --output report.json

  # CLI repair (in-place with backup by default)
  ebm repair book.epub

  # Batch operations
  ebm batch validate ./books --jobs 8
  ebm batch repair ./library`,
	}

	// Global flags available to all commands
	cmd.PersistentFlags().StringVarP(&flags.Format, "format", "f", "text", "Output format: text, json, markdown")
	cmd.PersistentFlags().StringVarP(&flags.Output, "output", "o", "", "Write a report to a new .txt, .md or .json file")
	cmd.PersistentFlags().BoolVarP(&flags.Verbose, "verbose", "v", false, "Enable verbose output")
	cmd.PersistentFlags().BoolVar(&flags.Color, "color", true, "Enable colorized output")
	cmd.PersistentFlags().StringVar(&flags.MinSeverity, "min-severity", "", "Minimum severity to include (info, warning, error)")
	cmd.PersistentFlags().StringSliceVar(&flags.Severities, "severity", nil, "Include only specific severities (repeatable)")
	cmd.PersistentFlags().IntVar(&flags.MaxErrors, "max-errors", 0, "Limit number of errors per report (0 = unlimited)")

	// Default run behavior: if args are provided, try to validate them
	cmd.Args = cobra.MaximumNArgs(1)
	cmd.RunE = func(c *cobra.Command, args []string) error {
		if len(args) == 0 {
			// Should have been handled by main.go (TUI mode), but if we get here:
			return c.Help()
		}

		// Check if first arg is a file or directory
		target := args[0]
		info, err := os.Stat(target)
		if err != nil {
			// If not a file/dir, and looks like a flag or unknown command, show help/error
			return fmt.Errorf("unknown command or file: %q\n\nRun 'ebm --help' for usage", target)
		}

		// If it's a directory, run batch validate
		if info.IsDir() {
			batchFlags := defaultBatchFlags(false)
			return runBatchValidate(c.Context(), target, batchFlags, flags)
		}

		// If it's a file, run single validate
		validateFlags := &validateFlags{}
		return runValidate(c.Context(), target, validateFlags, flags)
	}

	// Add subcommands
	cmd.AddCommand(newValidateCmd(flags))
	cmd.AddCommand(newRepairCmd(flags))
	cmd.AddCommand(newBatchCmd(flags))
	addFileCommands(cmd)
	cmd.AddCommand(NewCompletionCmd(cmd))

	cmd.SetOut(os.Stdout)
	cmd.SetErr(os.Stderr)

	return cmd
}

// Execute runs the CLI command
func Execute() error {
	cmd := NewRootCmd()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := cmd.ExecuteContext(ctx); err != nil {
		if !errors.Is(err, errUnsuccessful) {
			fmt.Fprintln(os.Stderr, report.Plain(err.Error()))
		}
		return err
	}
	return nil
}
