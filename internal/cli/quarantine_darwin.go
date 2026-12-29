package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"

	"github.com/petergi/ebook-mechanic-cli/internal/operations"
	"github.com/spf13/cobra"
)

func addFileCommands(root *cobra.Command) {
	root.AddCommand(newRecoverCmd())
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

func newRecoverCmd() *cobra.Command {
	var backup, output string
	cmd := &cobra.Command{Use: "recover <book>", Short: "Verify a repair record or copy its original to a new path", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if backup == "" {
			return fmt.Errorf("select the original snapshot with --backup")
		}
		for _, name := range []string{"output", "format", "min-severity", "max-errors", "severity"} {
			if cmd.Flags().Changed(name) {
				return fmt.Errorf("--%s is not supported with recover", name)
			}
		}
		state, err := operations.RecoverBook(cmd.Context(), args[0], backup, output)
		if err != nil {
			return err
		}
		if output == "" {
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Preview only. %q has %s. Original verified at %q. No files changed.\n", args[0], state, backup)
			return err
		}
		if _, err = fmt.Fprintf(cmd.OutOrStdout(), "%q has %s. Original copied to %q.\n", args[0], state, output); err != nil {
			return fmt.Errorf("original copied to %q, output failed: %w", output, err)
		}
		return nil
	}}
	cmd.Flags().StringVar(&backup, "backup", "", "Original snapshot beside intent.json")
	cmd.Flags().StringVar(&output, "copy-to", "", "Copy the original to a new file on the same volume")
	return cmd
}
