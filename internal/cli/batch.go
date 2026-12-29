package cli

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/schollz/progressbar/v3"
	"github.com/spf13/cobra"

	"github.com/petergi/ebook-mechanic-cli/internal/operations"
)

type batchFlags struct {
	jsonVersion     int
	jobs            int
	timeout         int
	recursive       bool
	maxDepth        int
	extensions      []string
	ignore          []string
	progress        string
	summaryOnly     bool
	backupDir       string
	continueOnError bool
	noBackup        bool
	aggressive      bool
	skipValidation  bool
}

func newBatchCmd(rootFlags *RootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "batch",
		Short: "Batch operations on multiple files",
		Long: `Process multiple EPUB and PDF files concurrently.

Batch operations use worker pools for efficient parallel processing.
The number of workers can be configured with the --jobs flag.`,
		Example: `  # Batch validate all files in a directory
  ebm batch validate ./books

  # Batch validate with custom worker count
  ebm batch validate ./library --jobs 8

  # Batch repair in-place with backups (default)
  ebm batch repair ./books

  # Batch operations with JSON output
  ebm batch validate ./library --format json --output results.json`,
	}

	cmd.AddCommand(newBatchValidateCmd(rootFlags))
	cmd.AddCommand(newBatchRepairCmd(rootFlags))

	return cmd
}

func newBatchValidateCmd(rootFlags *RootFlags) *cobra.Command {
	flags := defaultBatchFlags(false)

	cmd := &cobra.Command{
		Use:   "validate <directory>",
		Short: "Validate multiple EPUB and PDF files",
		Long: `Validate all EPUB and PDF files in a directory concurrently.

Files are processed using a worker pool for efficient parallel validation.
Progress is displayed in real-time showing completed/total files.`,
		Example: `  # Validate all files in directory
  ebm batch validate ./books

  # Validate with 8 workers
  ebm batch validate ./library --jobs 8

  # Validate recursively with JSON output
  ebm batch validate ./books --recursive --format json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runBatchValidate(cmd.Context(), args[0], flags, rootFlags)
		},
	}

	bindBatchFlags(cmd, flags)

	return cmd
}

func newBatchRepairCmd(rootFlags *RootFlags) *cobra.Command {
	flags := defaultBatchFlags(true)

	cmd := &cobra.Command{
		Use:   "repair <directory>",
		Short: "Repair multiple EPUB and PDF files",
		Long: `Repair all EPUB and PDF files in a directory concurrently.

Files are processed using a worker pool for efficient parallel repairs.
Progress is displayed in real-time showing completed/total files.`,
		Example: `  # Repair all files in-place with backups (default)
  ebm batch repair ./books

  # Repair with custom backup directory
  ebm batch repair ./library --backup-dir ./backups


  # Repair with 4 workers
  ebm batch repair ./books --jobs 4`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runBatchRepair(cmd.Context(), args[0], flags, rootFlags)
		},
	}

	bindBatchFlags(cmd, flags)
	cmd.Flags().StringVar(&flags.backupDir, "backup-dir", "", "Directory for backup files")
	cmd.Flags().BoolVar(&flags.aggressive, "aggressive", false, "Enable aggressive repairs (may drop content/structure)")

	return cmd
}

func runBatchValidate(ctx context.Context, dir string, f *batchFlags, root *RootFlags) error {
	return runBatch(ctx, dir, f, root, operations.OperationValidate)
}

func runBatchRepair(ctx context.Context, dir string, f *batchFlags, root *RootFlags) error {
	return runBatch(ctx, dir, f, root, operations.OperationRepair)
}

func runBatch(ctx context.Context, dir string, f *batchFlags, root *RootFlags, op operations.OperationType) (err error) {
	if f.jobs < 1 || f.jobs > 64 {
		return fmt.Errorf("--jobs must be 1-64")
	}
	if f.timeout < 1 || int64(f.timeout) > math.MaxInt64/int64(time.Second) {
		return fmt.Errorf("--timeout must be a positive number of seconds in range")
	}
	switch f.progress {
	case "auto", "simple", "none":
	default:
		return fmt.Errorf("unknown --progress %q", f.progress)
	}
	if f.noBackup || f.skipValidation {
		return fmt.Errorf("in-place repair requires backup and validation")
	}
	if f.aggressive {
		fmt.Fprintln(os.Stderr, "Warning: aggressive repairs may discard content or restructure the book.")
	}
	opts, err := NewReportOptions(root)
	if err != nil {
		return err
	}
	if f.jsonVersion == 2 && opts.Format != FormatJSON || f.jsonVersion < 1 || f.jsonVersion > 2 {
		return fmt.Errorf("choose --json-version 1 or use --format json with --json-version 2")
	}
	opts.Version = f.jsonVersion
	opts.SummaryOnly = f.summaryOnly
	files, err := operations.Discover(ctx, dir, operations.FindFilesOptions{
		Recursive: f.recursive, MaxDepth: f.maxDepth, Extensions: f.extensions, Ignore: f.ignore, Repair: op == operations.OperationRepair,
		Warn: func(path string) { fmt.Fprintf(os.Stderr, "Skipping possible legacy backup %q\n", path) },
	})
	if err != nil {
		return fmt.Errorf("scan failed: %w", err)
	}
	if len(files) == 0 {
		return fmt.Errorf("no matching books in %q", dir)
	}
	cfg := operations.DefaultBatchConfig()
	cfg.NumWorkers = min(len(files), f.jobs)
	cfg.Timeout = time.Duration(f.timeout) * time.Second
	cfg.StopOnError = !f.continueOnError
	cfg.BackupDir = f.backupDir
	cfg.Aggressive = f.aggressive
	cfg.SummaryOnly = f.summaryOnly
	if opts.Version == 2 && !opts.SummaryOnly {
		if err = opts.startSpool(); err != nil {
			return fmt.Errorf("prepare detailed report: %w", err)
		}
		defer func() { err = errors.Join(err, opts.spool.close()) }()
		cfg.StoreDetail = opts.storeRow
	}
	if err = opts.reserve(); err != nil {
		return err
	}
	defer opts.close()
	if opts.Verbose {
		fmt.Fprintf(os.Stderr, "%s: %d files, up to %d workers, timeout %s\n", op, len(files), cfg.NumWorkers, cfg.Timeout)
	}
	bp := operations.NewBatchProcessor(ctx, cfg)
	start := time.Now()
	done := make(chan []operations.Result, 1)
	go func() { done <- bp.Execute(files, op) }()
	var bar *progressbar.ProgressBar
	if f.progress == "auto" && isTerminal() {
		bar = progressbar.NewOptions(len(files), progressbar.OptionSetWriter(os.Stderr), progressbar.OptionThrottle(100*time.Millisecond), progressbar.OptionShowCount())
	}
	for update := range bp.ProgressChannel() {
		if bar != nil {
			_ = bar.Set(update.Completed)
		} else if f.progress == "simple" {
			fmt.Fprintf(os.Stderr, "%d/%d %q\n", update.Completed, update.Total, update.Current)
		}
	}
	results := <-done
	if bar != nil {
		_ = bar.Clear()
	}
	summary := operations.AggregateResults(results, time.Since(start), op)
	summary.Options = operations.BatchOptions{NumWorkers: cfg.NumWorkers, Aggressive: cfg.Aggressive}
	if err = bp.ReportError(); err != nil {
		err = fmt.Errorf("stage detailed report: %w", err)
	} else if op == operations.OperationRepair {
		err = WriteBatchRepairReport(&summary, opts)
	} else {
		err = WriteBatchValidationReport(&summary, opts)
	}
	if err != nil {
		var recovery strings.Builder
		for _, r := range results {
			if r.Repair != nil && r.Repair.BackupPath != "" {
				fmt.Fprintf(&recovery, "\n%q %s, backup %q", r.FilePath, r.Status, r.Repair.BackupPath)
			}
		}
		return fmt.Errorf("report failure: %w%s", err, recovery.String())
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(summary.Failed) > 0 {
		return errUnsuccessful
	}
	return nil
}

func isTerminal() bool {
	info, err := os.Stderr.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func defaultBatchFlags(repair bool) *batchFlags {
	f := &batchFlags{recursive: true, continueOnError: true, maxDepth: -1, jobs: operations.DefaultBatchConfig().NumWorkers, timeout: 30, progress: "auto", jsonVersion: 1}
	if repair {
		f.timeout = 60
	}
	return f
}
func bindBatchFlags(cmd *cobra.Command, flags *batchFlags) {
	cmd.Flags().IntVar(&flags.jsonVersion, "json-version", flags.jsonVersion, "Batch JSON schema (1 or 2, requires JSON for version 2)")
	cmd.Flags().IntVarP(&flags.jobs, "jobs", "j", flags.jobs, "Number of concurrent workers")
	cmd.Flags().IntVar(&flags.timeout, "timeout", flags.timeout, "Timeout per file in seconds")
	cmd.Flags().BoolVarP(&flags.recursive, "recursive", "r", flags.recursive, "Process subdirectories recursively")
	cmd.Flags().IntVar(&flags.maxDepth, "max-depth", flags.maxDepth, "Maximum directory depth (-1 = unlimited)")
	cmd.Flags().StringSliceVar(&flags.extensions, "ext", nil, "File extensions to include (default: .epub, .pdf)")
	cmd.Flags().StringSliceVar(&flags.ignore, "ignore", nil, "Glob patterns to ignore")
	cmd.Flags().StringVar(&flags.progress, "progress", flags.progress, "Progress output mode (auto, simple, none)")
	cmd.Flags().BoolVar(&flags.summaryOnly, "summary-only", false, "Only print summary output")
	cmd.Flags().BoolVar(&flags.continueOnError, "continue-on-error", flags.continueOnError, "Continue processing on individual file errors")
}
