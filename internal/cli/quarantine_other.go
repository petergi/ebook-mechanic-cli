//go:build !darwin

package cli

import "github.com/spf13/cobra"

func addFileCommands(*cobra.Command) {}
