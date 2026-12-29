package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"

	"github.com/petergi/ebook-mechanic-cli/internal/operations"
	"github.com/spf13/cobra"
)

func addQuarantine(root *cobra.Command) {
	var unmanaged, empty, apply, restore bool
	cmd := &cobra.Command{
		Use:   "quarantine <folder>",
		Short: "Preview one unmanaged metadata folder or review a restore",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !unmanaged {
				return fmt.Errorf("confirm that this is outside managed collections with --unmanaged")
			}
			for _, name := range []string{"output", "format", "min-severity", "max-errors", "severity"} {
				if cmd.Flags().Changed(name) {
					return fmt.Errorf("--%s is not supported with quarantine", name)
				}
			}
			var destination string
			err := operations.ReviewFolder(cmd.Context(), args[0], restore, empty, func(p operations.FolderReview) (bool, error) {
				out := cmd.OutOrStdout()
				destination = p.To
				if _, err := fmt.Fprintf(out, "Move %q to %q\n", p.From, p.To); err != nil {
					return false, err
				}
				if empty {
					if _, err := fmt.Fprintln(out, "Empty directory only"); err != nil {
						return false, err
					}
				}
				for _, file := range p.Files {
					if _, err := fmt.Fprintf(out, "  %q\n", file); err != nil {
						return false, err
					}
				}
				if !apply {
					_, err := fmt.Fprintln(out, "Preview only. Nothing moved.")
					return false, err
				}
				if _, err := fmt.Fprintf(out, "Type %s to approve this exact move: ", p.Phrase); err != nil {
					return false, err
				}
				reader := contextReader{cmd.Context(), os.Stdin}
				line, err := bufio.NewReader(io.LimitReader(reader, 128)).ReadString('\n')
				if err != nil {
					return false, err
				}
				if line != p.Phrase+"\n" {
					return false, fmt.Errorf("approval did not match, nothing moved")
				}
				return true, nil
			})
			if err != nil {
				return err
			}
			if apply {
				if _, err = fmt.Fprintf(cmd.OutOrStdout(), "Moved to %q\n", destination); err != nil {
					return fmt.Errorf("move completed to %q, output failed: %w", destination, err)
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&unmanaged, "unmanaged", false, "Confirm the collection is unmanaged")
	cmd.Flags().BoolVar(&empty, "empty", false, "Review a completely empty directory separately")
	cmd.Flags().BoolVar(&restore, "restore", false, "Restore one quarantined folder to its recorded origin")
	cmd.Flags().BoolVar(&apply, "apply", false, "Prompt for approval after displaying the plan")
	root.AddCommand(cmd)
}
