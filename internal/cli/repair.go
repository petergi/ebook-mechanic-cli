package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/petergi/ebook-mechanic-cli/internal/operations"
	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

type repairFlags struct {
	backupDir    string
	skipValidate bool
	noBackup     bool
	aggressive   bool
}

func newRepairCmd(rootFlags *RootFlags) *cobra.Command {
	flags := &repairFlags{}

	cmd := &cobra.Command{
		Use:   "repair <file>",
		Short: "Repair a single EPUB or PDF file",
		Long: `Repair an EPUB or PDF file by fixing detected issues.

Repairs run in-place by default. Backup and validation are required.`,
		Example: `  # Repair in-place with backup (default)
  ebm repair book.epub

  # Repair with custom backup directory
  ebm repair book.epub --backup-dir ./backups`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRepair(cmd.Context(), args[0], flags, rootFlags)
		},
	}

	cmd.Flags().StringVar(&flags.backupDir, "backup-dir", "", "Directory for backup files (default: same as input)")
	cmd.Flags().BoolVar(&flags.aggressive, "aggressive", false, "Enable aggressive repairs (may drop content/structure)")

	return cmd
}

func runRepair(ctx context.Context, filePath string, flags *repairFlags, rootFlags *RootFlags) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	// Validate flags
	if flags.noBackup || flags.skipValidate {
		return fmt.Errorf("in-place repair requires backup and validation")
	}
	if flags.aggressive {
		fmt.Fprintln(os.Stderr, "Warning: aggressive repairs may discard content or restructure the book.")
	}

	// Create report options
	opts, err := NewReportOptions(rootFlags)
	if err != nil {
		return fmt.Errorf("invalid report options: %w", err)
	}

	if opts.Verbose {
		fmt.Fprintf(os.Stderr, "Inspecting %q for verified repair\n", filePath)
	}
	op := operations.NewRepairOperation(ctx).WithAggressive(flags.aggressive)

	mode := operations.RepairSaveModeBackupOriginal
	if err := opts.reserve(); err != nil {
		return err
	}
	defer opts.close()
	result, _, repairErr := repairInPlace(op, filePath, mode, flags.backupDir)
	if repairErr != nil {
		if result == nil {
			result = &ebmlib.RepairResult{}
		}
		result.Error = repairErr
		result.Success = false
	}
	if err := WriteRepairReport(result, result.Report, opts); err != nil {
		return errors.Join(repairErr, fmt.Errorf("report failed for %q (repair success=%t, backup=%q): %w", filePath, result.Success, result.BackupPath, err))
	}
	if repairErr != nil {
		return fmt.Errorf("repair failed: %w", repairErr)
	}
	if !result.Success {
		return errUnsuccessful
	}

	return nil
}

func repairInPlace(op *operations.RepairOperation, filePath string, mode operations.RepairSaveMode, backupDir string) (*ebmlib.RepairResult, string, error) {
	return op.ExecuteWithSaveMode(filePath, mode, backupDir)
}
